package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"

	"github.com/maxim/dockup/internal/docker"
)

// ErrUnsupported marks containers that cannot be updated safely.
var ErrUnsupported = errors.New("container cannot be updated automatically")

// BuildCreateSpec turns an inspect response into a create request that
// preserves the container configuration.
func BuildCreateSpec(inspect container.InspectResponse) (docker.CreateSpec, error) {
	if inspect.ContainerJSONBase == nil {
		return docker.CreateSpec{}, fmt.Errorf("%w: container data is incomplete", ErrUnsupported)
	}
	if inspect.Config == nil || inspect.HostConfig == nil {
		return docker.CreateSpec{}, fmt.Errorf("%w: container configuration is incomplete", ErrUnsupported)
	}
	if inspect.HostConfig.AutoRemove {
		return docker.CreateSpec{}, fmt.Errorf("%w: auto-remove containers (--rm) cannot be rolled back", ErrUnsupported)
	}
	if isSwarmContainer(inspect.Config.Labels) {
		return docker.CreateSpec{}, fmt.Errorf("%w: Swarm tasks are managed by Docker Swarm", ErrUnsupported)
	}
	if strings.HasPrefix(string(inspect.HostConfig.NetworkMode), "container:") {
		return docker.CreateSpec{}, fmt.Errorf("%w: containers sharing another container network namespace cannot be recreated", ErrUnsupported)
	}

	name := strings.TrimPrefix(inspect.Name, "/")
	if name == "" {
		return docker.CreateSpec{}, fmt.Errorf("%w: container name is empty", ErrUnsupported)
	}
	if strings.TrimSpace(inspect.Config.Image) == "" {
		return docker.CreateSpec{}, fmt.Errorf("%w: container image is empty", ErrUnsupported)
	}

	config, err := clone(inspect.Config)
	if err != nil {
		return docker.CreateSpec{}, fmt.Errorf("copy container config: %w", err)
	}
	hostConfig, err := clone(inspect.HostConfig)
	if err != nil {
		return docker.CreateSpec{}, fmt.Errorf("copy host config: %w", err)
	}

	hostConfig.ContainerIDFile = ""
	hostConfig.Mounts = planMounts(inspect)

	return docker.CreateSpec{
		Name:       name,
		Config:     config,
		HostConfig: hostConfig,
		Networking: planNetworking(inspect),
	}, nil
}

// StaticNetworks returns networks where the container holds a static address.
// The old container must leave these networks before the new one can claim the
// same address.
func StaticNetworks(inspect container.InspectResponse) []string {
	if inspect.NetworkSettings == nil {
		return nil
	}
	var out []string
	for name, endpoint := range inspect.NetworkSettings.Networks {
		if endpoint == nil || endpoint.IPAMConfig == nil {
			continue
		}
		if endpoint.IPAMConfig.IPv4Address != "" || endpoint.IPAMConfig.IPv6Address != "" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func planMounts(inspect container.InspectResponse) []mount.Mount {
	planned := append([]mount.Mount(nil), inspect.HostConfig.Mounts...)
	covered := make(map[string]bool)

	for _, bind := range inspect.HostConfig.Binds {
		if target := bindTarget(bind); target != "" {
			covered[target] = true
		}
	}
	for _, item := range planned {
		if item.Target != "" {
			covered[item.Target] = true
		}
	}

	for _, item := range inspect.Mounts {
		if item.Destination == "" || covered[item.Destination] {
			continue
		}
		switch item.Type {
		case mount.TypeVolume:
			source := item.Name
			if source == "" {
				source = item.Source
			}
			planned = append(planned, mount.Mount{
				Type:     mount.TypeVolume,
				Source:   source,
				Target:   item.Destination,
				ReadOnly: !item.RW,
			})
		case mount.TypeBind:
			planned = append(planned, mount.Mount{
				Type:     mount.TypeBind,
				Source:   item.Source,
				Target:   item.Destination,
				ReadOnly: !item.RW,
			})
		default:
			continue
		}
		covered[item.Destination] = true
	}

	return planned
}

func bindTarget(bind string) string {
	parts := strings.SplitN(bind, ":", 3)
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

func planNetworking(inspect container.InspectResponse) *network.NetworkingConfig {
	if inspect.NetworkSettings == nil || len(inspect.NetworkSettings.Networks) == 0 {
		return nil
	}

	endpoints := make(map[string]*network.EndpointSettings, len(inspect.NetworkSettings.Networks))
	for name, endpoint := range inspect.NetworkSettings.Networks {
		if endpoint == nil {
			endpoints[name] = &network.EndpointSettings{}
			continue
		}
		cloned, err := clone(endpoint)
		if err != nil {
			endpoints[name] = &network.EndpointSettings{}
			continue
		}
		endpoints[name] = sanitizeEndpoint(cloned)
	}
	return &network.NetworkingConfig{EndpointsConfig: endpoints}
}

func sanitizeEndpoint(endpoint *network.EndpointSettings) *network.EndpointSettings {
	endpoint.NetworkID = ""
	endpoint.EndpointID = ""
	endpoint.Gateway = ""
	endpoint.IPAddress = ""
	endpoint.IPPrefixLen = 0
	endpoint.IPv6Gateway = ""
	endpoint.GlobalIPv6Address = ""
	endpoint.GlobalIPv6PrefixLen = 0
	endpoint.MacAddress = ""
	endpoint.DNSNames = nil
	return endpoint
}

func isSwarmContainer(labels map[string]string) bool {
	return labels["com.docker.swarm.service.id"] != "" ||
		labels["com.docker.swarm.task.id"] != "" ||
		labels["com.docker.swarm.service.name"] != ""
}

func clone[T any](value *T) (*T, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
