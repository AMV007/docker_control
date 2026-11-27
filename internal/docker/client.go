package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/registry"
	"github.com/docker/docker/client"

	"github.com/maxim/dockup/internal/model"
)

const listInspectWorkers = 8

type batchResult[T any] struct {
	value T
	err   error
}

// batchInspect runs inspect calls concurrently while keeping the number of
// in-flight Docker requests bounded.
func batchInspect[T any](ctx context.Context, count, workers int, inspect func(context.Context, int) (T, error)) []batchResult[T] {
	results := make([]batchResult[T], count)
	if count == 0 {
		return results
	}
	if workers < 1 {
		workers = 1
	}
	if workers > count {
		workers = count
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if err := ctx.Err(); err != nil {
					results[index] = batchResult[T]{err: err}
					continue
				}
				value, err := inspect(ctx, index)
				results[index] = batchResult[T]{value: value, err: err}
			}
		}()
	}
	for index := 0; index < count; index++ {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return results
}

// Client is the Docker Engine adapter.
type Client struct {
	cli *client.Client
	log *slog.Logger
}

// New creates a Docker client. An empty host uses the Docker environment
// defaults (usually the local Unix socket).
func New(host string, logger *slog.Logger) (*Client, error) {
	if logger == nil {
		logger = slog.Default()
	}
	opts := []client.Opt{client.FromEnv, client.WithAPIVersionNegotiation()}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &Client{cli: cli, log: logger}, nil
}

// Close releases the client.
func (c *Client) Close() error {
	return c.cli.Close()
}

// Info returns the Docker engine version.
func (c *Client) Info(ctx context.Context) (Info, error) {
	version, err := c.cli.ServerVersion(ctx)
	if err != nil {
		return Info{}, fmt.Errorf("docker server version: %w", err)
	}
	return Info{
		Version:    version.Version,
		APIVersion: version.APIVersion,
		OS:         version.Os,
		Arch:       version.Arch,
	}, nil
}

// List returns all containers with image digests and health information.
func (c *Client) List(ctx context.Context) ([]model.Container, error) {
	summaries, err := c.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	inspectResults := batchInspect(ctx, len(summaries), listInspectWorkers, func(ctx context.Context, index int) (container.InspectResponse, error) {
		return c.cli.ContainerInspect(ctx, summaries[index].ID)
	})

	imageIDs := make([]string, 0, len(summaries))
	seenImages := make(map[string]struct{}, len(summaries))
	for _, summary := range summaries {
		if summary.ImageID == "" {
			continue
		}
		if _, ok := seenImages[summary.ImageID]; ok {
			continue
		}
		seenImages[summary.ImageID] = struct{}{}
		imageIDs = append(imageIDs, summary.ImageID)
	}
	imageResults := batchInspect(ctx, len(imageIDs), listInspectWorkers, func(ctx context.Context, index int) ([]string, error) {
		imageInfo, err := c.cli.ImageInspect(ctx, imageIDs[index])
		if err != nil {
			return nil, err
		}
		return imageInfo.RepoDigests, nil
	})
	digestCache := make(map[string][]string, len(imageIDs))
	for index, result := range imageResults {
		if result.err != nil {
			if ctx.Err() == nil {
				c.log.Warn("inspect image failed", "image", imageIDs[index], "error", result.err)
			}
			continue
		}
		digestCache[imageIDs[index]] = result.value
	}

	out := make([]model.Container, 0, len(summaries))
	for index, summary := range summaries {
		result := inspectResults[index]
		if result.err != nil {
			if client.IsErrNotFound(result.err) || ctx.Err() != nil {
				continue
			}
			c.log.Warn("inspect container failed", "container", summary.ID, "error", result.err)
			continue
		}
		out = append(out, MapInspect(result.value, digestCache[summary.ImageID]))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Inspect returns the full Docker inspect response.
func (c *Client) Inspect(ctx context.Context, name string) (container.InspectResponse, error) {
	inspect, err := c.cli.ContainerInspect(ctx, name)
	if err != nil {
		return container.InspectResponse{}, fmt.Errorf("inspect container %q: %w", name, err)
	}
	return inspect, nil
}

// ImageDigests returns the repository digests of a local image.
func (c *Client) ImageDigests(ctx context.Context, imageID string) ([]string, error) {
	inspect, err := c.cli.ImageInspect(ctx, imageID)
	if err != nil {
		return nil, fmt.Errorf("inspect image %q: %w", imageID, err)
	}
	return inspect.RepoDigests, nil
}

// Pull downloads an image and returns its local ID and repo digests.
func (c *Client) Pull(ctx context.Context, ref string, credential *model.RegistryCredential) (PullResult, error) {
	options := image.PullOptions{}
	if credential != nil {
		auth, err := registry.EncodeAuthConfig(registry.AuthConfig{
			Username:      credential.Username,
			Password:      credential.Password,
			ServerAddress: credential.Host,
		})
		if err != nil {
			return PullResult{}, fmt.Errorf("encode registry auth: %w", err)
		}
		options.RegistryAuth = auth
	}

	stream, err := c.cli.ImagePull(ctx, ref, options)
	if err != nil {
		return PullResult{}, fmt.Errorf("pull image %q: %w", ref, err)
	}
	defer stream.Close()

	if err := drainPullStream(stream); err != nil {
		return PullResult{}, fmt.Errorf("pull image %q: %w", ref, err)
	}

	inspect, err := c.cli.ImageInspect(ctx, ref)
	if err != nil {
		return PullResult{}, fmt.Errorf("inspect pulled image %q: %w", ref, err)
	}
	return PullResult{ImageID: inspect.ID, RepoDigests: inspect.RepoDigests}, nil
}

func drainPullStream(stream io.Reader) error {
	decoder := json.NewDecoder(stream)
	for {
		var message struct {
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read pull progress: %w", err)
		}
		if message.Error != "" {
			if message.ErrorDetail != nil && message.ErrorDetail.Message != "" {
				return errors.New(message.ErrorDetail.Message)
			}
			return errors.New(message.Error)
		}
	}
}

// Create creates a container from a recreate specification.
func (c *Client) Create(ctx context.Context, spec CreateSpec) (string, error) {
	if spec.Config == nil || spec.HostConfig == nil {
		return "", fmt.Errorf("create spec is incomplete")
	}
	response, err := c.cli.ContainerCreate(ctx, spec.Config, spec.HostConfig, spec.Networking, nil, spec.Name)
	if err != nil {
		return "", fmt.Errorf("create container %q: %w", spec.Name, err)
	}
	for _, warning := range response.Warnings {
		c.log.Warn("docker create warning", "container", spec.Name, "warning", warning)
	}
	return response.ID, nil
}

// Start starts a container.
func (c *Client) Start(ctx context.Context, id string) error {
	if err := c.cli.ContainerStart(ctx, id, container.StartOptions{}); err != nil {
		return fmt.Errorf("start container: %w", err)
	}
	return nil
}

// Stop stops a container.
func (c *Client) Stop(ctx context.Context, id string, timeout *int) error {
	if err := c.cli.ContainerStop(ctx, id, container.StopOptions{Timeout: timeout}); err != nil {
		return fmt.Errorf("stop container: %w", err)
	}
	return nil
}

// Remove removes a container.
func (c *Client) Remove(ctx context.Context, id string, removeVolumes bool) error {
	err := c.cli.ContainerRemove(ctx, id, container.RemoveOptions{
		Force:         true,
		RemoveVolumes: removeVolumes,
	})
	if err != nil {
		return fmt.Errorf("remove container: %w", err)
	}
	return nil
}

// Rename renames a container.
func (c *Client) Rename(ctx context.Context, id, name string) error {
	if err := c.cli.ContainerRename(ctx, id, name); err != nil {
		return fmt.Errorf("rename container to %q: %w", name, err)
	}
	return nil
}

// DisconnectNetwork removes a container from a network.
func (c *Client) DisconnectNetwork(ctx context.Context, id, networkName string, force bool) error {
	if err := c.cli.NetworkDisconnect(ctx, networkName, id, force); err != nil {
		return fmt.Errorf("disconnect container from network %q: %w", networkName, err)
	}
	return nil
}

// ConnectNetwork attaches a container to a network.
func (c *Client) ConnectNetwork(ctx context.Context, id, networkName string, endpoint *network.EndpointSettings) error {
	if err := c.cli.NetworkConnect(ctx, networkName, id, endpoint); err != nil {
		return fmt.Errorf("connect container to network %q: %w", networkName, err)
	}
	return nil
}

// WaitHealthy waits until the container is healthy or has stayed running for
// the settle period when no healthcheck exists.
func (c *Client) WaitHealthy(ctx context.Context, id string, timeout, settle time.Duration) error {
	return waitForHealth(ctx, func(ctx context.Context) (*container.State, error) {
		inspect, err := c.cli.ContainerInspect(ctx, id)
		if err != nil {
			return nil, err
		}
		return inspect.State, nil
	}, timeout, settle, time.Second)
}

var _ Engine = (*Client)(nil)
