package docker

import (
	"context"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"

	"github.com/maxim/dockup/internal/model"
)

// Info describes the Docker engine.
type Info struct {
	Version    string `json:"version"`
	APIVersion string `json:"apiVersion"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
}

// PullResult describes a pulled image.
type PullResult struct {
	ImageID     string
	RepoDigests []string
}

// CreateSpec is everything needed to recreate a container.
type CreateSpec struct {
	Name       string
	Config     *container.Config
	HostConfig *container.HostConfig
	Networking *network.NetworkingConfig
}

// Engine is the subset of Docker operations used by DockUp.
type Engine interface {
	Info(ctx context.Context) (Info, error)
	List(ctx context.Context) ([]model.Container, error)
	Inspect(ctx context.Context, name string) (container.InspectResponse, error)
	ImageDigests(ctx context.Context, imageID string) ([]string, error)
	Pull(ctx context.Context, ref string, credential *model.RegistryCredential) (PullResult, error)
	Create(ctx context.Context, spec CreateSpec) (string, error)
	Start(ctx context.Context, id string) error
	Stop(ctx context.Context, id string, timeout *int) error
	Remove(ctx context.Context, id string, removeVolumes bool) error
	Rename(ctx context.Context, id, name string) error
	DisconnectNetwork(ctx context.Context, id, networkName string, force bool) error
	ConnectNetwork(ctx context.Context, id, networkName string, endpoint *network.EndpointSettings) error
	WaitHealthy(ctx context.Context, id string, timeout, settle time.Duration) error
}
