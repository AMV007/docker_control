package docker

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

func inspectFixture() container.InspectResponse {
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:      "abc123",
			Name:    "/web",
			Image:   "sha256:local",
			Created: "2026-11-20T10:30:00.123456789Z",
			State: &container.State{
				Status:  container.StateRunning,
				Running: true,
				Health:  &container.Health{Status: container.Healthy},
			},
			HostConfig: &container.HostConfig{
				RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			},
		},
		Config: &container.Config{
			Image: "ghcr.io/acme/web:1.4.2",
			Labels: map[string]string{
				LabelComposeProject: "stack",
				LabelComposeService: "web",
			},
			Env: []string{"A=1"},
		},
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				"stack_default": {},
				"bridge":        {},
			},
			NetworkSettingsBase: container.NetworkSettingsBase{
				Ports: nat.PortMap{
					"80/tcp":  []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
					"443/tcp": nil,
				},
			},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeVolume, Name: "data", Destination: "/data", RW: true},
			{Type: mount.TypeBind, Source: "/host/cfg", Destination: "/cfg", RW: false},
		},
	}
}

func TestMapInspect(t *testing.T) {
	mapped := MapInspect(inspectFixture(), []string{"ghcr.io/acme/web@sha256:remote"})

	if mapped.ID != "abc123" || mapped.Name != "web" {
		t.Fatalf("identity = %q %q", mapped.ID, mapped.Name)
	}
	if mapped.Image != "ghcr.io/acme/web:1.4.2" || mapped.Tag != "1.4.2" {
		t.Fatalf("image = %q tag = %q", mapped.Image, mapped.Tag)
	}
	if mapped.State != container.StateRunning || mapped.Health != container.Healthy {
		t.Fatalf("state = %q health = %q", mapped.State, mapped.Health)
	}
	if mapped.Project != "stack" || mapped.Service != "web" {
		t.Fatalf("project = %q service = %q", mapped.Project, mapped.Service)
	}
	if mapped.RestartPolicy != string(container.RestartPolicyUnlessStopped) {
		t.Fatalf("restart policy = %q", mapped.RestartPolicy)
	}
	if len(mapped.Networks) != 2 || mapped.Networks[0] != "bridge" || mapped.Networks[1] != "stack_default" {
		t.Fatalf("networks = %v", mapped.Networks)
	}
	if len(mapped.Ports) != 2 {
		t.Fatalf("ports = %+v", mapped.Ports)
	}
	if len(mapped.Mounts) != 2 || mapped.Mounts[0].Name != "data" || !mapped.Mounts[1].ReadOnly {
		t.Fatalf("mounts = %+v", mapped.Mounts)
	}
	if len(mapped.RepoDigests) != 1 {
		t.Fatalf("repo digests = %v", mapped.RepoDigests)
	}
	if mapped.UnsafeReason != "" {
		t.Fatalf("unexpected unsafe reason %q", mapped.UnsafeReason)
	}
	if mapped.Created.IsZero() || mapped.Created.Year() != 2026 {
		t.Fatalf("created = %v", mapped.Created)
	}
	if mapped.Check.Status != "unknown" {
		t.Fatalf("check status = %q", mapped.Check.Status)
	}
}

func TestMapInspectUnsafeContainers(t *testing.T) {
	autoRemove := inspectFixture()
	autoRemove.HostConfig.AutoRemove = true
	if mapped := MapInspect(autoRemove, nil); mapped.UnsafeReason == "" {
		t.Fatal("auto-remove container is not marked unsafe")
	}

	swarm := inspectFixture()
	swarm.Config.Labels["com.docker.swarm.service.id"] = "service-id"
	if mapped := MapInspect(swarm, nil); mapped.UnsafeReason == "" {
		t.Fatal("swarm container is not marked unsafe")
	}

	sharedNamespace := inspectFixture()
	sharedNamespace.HostConfig.NetworkMode = "container:other"
	if mapped := MapInspect(sharedNamespace, nil); mapped.UnsafeReason == "" {
		t.Fatal("container network namespace is not marked unsafe")
	}
}

func TestMapInspectPinnedImageAndDefaults(t *testing.T) {
	pinned := inspectFixture()
	pinned.Config.Image = "alpine@sha256:" + "b" + "000000000000000000000000000000000000000000000000000000000000000"
	mapped := MapInspect(pinned, nil)
	if mapped.Tag == "" {
		t.Fatal("pinned tag is empty")
	}

	empty := container.InspectResponse{}
	mapped = MapInspect(empty, nil)
	if mapped.State != "" || mapped.Health != "none" {
		t.Fatalf("empty inspect mapped to %+v", mapped)
	}
}

func TestMapInspectNoHealthcheck(t *testing.T) {
	fixture := inspectFixture()
	fixture.State.Health = nil
	mapped := MapInspect(fixture, nil)
	if mapped.Health != "none" {
		t.Fatalf("health = %q", mapped.Health)
	}
}
