package docker

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"

	"github.com/maxim/dockup/internal/model"
)

// Labels that identify Container Manager projects and Swarm tasks.
const (
	LabelComposeProject = "com.docker.compose.project"
	LabelComposeService = "com.docker.compose.service"
	LabelAutoUpdate     = model.LabelAutoUpdate
	labelSwarmService   = "com.docker.swarm.service.id"
	labelSwarmTask      = "com.docker.swarm.task.id"
)

// MapInspect converts a Docker inspect response into the dashboard model.
func MapInspect(inspect container.InspectResponse, repoDigests []string) model.Container {
	base := container.ContainerJSONBase{}
	if inspect.ContainerJSONBase != nil {
		base = *inspect.ContainerJSONBase
	}

	out := model.Container{
		ID:          base.ID,
		RepoDigests: append([]string(nil), repoDigests...),
		Created:     parseCreated(base.Created),
		Health:      "none",
		Check:       model.CheckResult{Status: model.UpdateUnknown},
	}

	out.Name = strings.TrimPrefix(base.Name, "/")
	out.ImageID = base.Image
	if base.State != nil {
		out.State = base.State.Status
		if base.State.Health != nil && base.State.Health.Status != "" {
			out.Health = base.State.Health.Status
		}
		if base.State.Status == "" && base.State.Running {
			out.State = container.StateRunning
		}
	}

	if inspect.Config != nil {
		out.Image = inspect.Config.Image
		if ref, err := ParseImageRef(out.Image); err == nil {
			out.Tag = ref.Tag
			if ref.Pinned {
				out.Tag = ref.Digest
			}
		}
		out.Project = inspect.Config.Labels[LabelComposeProject]
		out.Service = inspect.Config.Labels[LabelComposeService]
		if len(inspect.Config.Labels) > 0 {
			out.Labels = make(map[string]string, len(inspect.Config.Labels))
			for key, value := range inspect.Config.Labels {
				out.Labels[key] = value
			}
		}
		if out.Name == "" {
			out.Name = inspect.Config.Hostname
		}
		if inspect.Config.Labels != nil {
			swarm := inspect.Config.Labels[labelSwarmService] != "" || inspect.Config.Labels[labelSwarmTask] != ""
			if swarm {
				out.UnsafeReason = "Swarm tasks are managed by Docker Swarm and cannot be rolled back"
			}
		}
	}

	if base.HostConfig != nil {
		out.RestartPolicy = string(base.HostConfig.RestartPolicy.Name)
		if base.HostConfig.AutoRemove {
			if out.UnsafeReason != "" {
				out.UnsafeReason += "; "
			}
			out.UnsafeReason += "Auto-remove containers (--rm) cannot be rolled back"
		}
		if strings.HasPrefix(string(base.HostConfig.NetworkMode), "container:") {
			if out.UnsafeReason != "" {
				out.UnsafeReason += "; "
			}
			out.UnsafeReason += "Containers sharing another container network namespace cannot be recreated"
		}
	}

	if inspect.NetworkSettings != nil {
		for name, endpoint := range inspect.NetworkSettings.Networks {
			if endpoint != nil {
				out.Networks = append(out.Networks, name)
			}
		}
		sort.Strings(out.Networks)
		out.Ports = mapPorts(inspect)
	}

	for _, mount := range inspect.Mounts {
		out.Mounts = append(out.Mounts, model.Mount{
			Type:        string(mount.Type),
			Name:        mount.Name,
			Source:      mount.Source,
			Destination: mount.Destination,
			ReadOnly:    !mount.RW,
		})
	}

	return out
}

func mapPorts(inspect container.InspectResponse) []model.Port {
	if inspect.NetworkSettings == nil || len(inspect.NetworkSettings.Ports) == 0 {
		return nil
	}
	out := make([]model.Port, 0, len(inspect.NetworkSettings.Ports))
	for port, bindings := range inspect.NetworkSettings.Ports {
		containerPort, protocol, err := parsePortKey(string(port))
		if err != nil {
			continue
		}
		if len(bindings) == 0 {
			out = append(out, model.Port{ContainerPort: containerPort, Protocol: protocol})
			continue
		}
		for _, binding := range bindings {
			hostPort, _ := strconv.ParseUint(binding.HostPort, 10, 16)
			out = append(out, model.Port{
				ContainerPort: containerPort,
				HostPort:      uint16(hostPort),
				HostIP:        binding.HostIP,
				Protocol:      protocol,
			})
		}
	}
	return out
}

func parsePortKey(key string) (uint16, string, error) {
	portPart, protocol, found := strings.Cut(key, "/")
	if !found {
		protocol = "tcp"
	}
	port, err := strconv.ParseUint(portPart, 10, 16)
	if err != nil {
		return 0, "", err
	}
	return uint16(port), protocol, nil
}

func parseCreated(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
