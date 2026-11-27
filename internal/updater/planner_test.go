package updater

import (
	"errors"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/docker/go-units"

	"github.com/maxim/dockup/internal/docker"
)

func plannerFixture() container.InspectResponse {
	stopTimeout := 15
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:      "id-web",
			Name:    "/web",
			Image:   "sha256:old",
			Created: "2026-11-20T10:30:00Z",
			State:   &container.State{Status: container.StateRunning, Running: true},
			HostConfig: &container.HostConfig{
				Binds: []string{"cache:/cache", "/host/cfg:/cfg:ro"},
				PortBindings: nat.PortMap{
					"80/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
				},
				RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
				CapAdd:        []string{"NET_ADMIN"},
				Privileged:    true,
				Sysctls:       map[string]string{"net.ipv4.ip_forward": "1"},
				Tmpfs:         map[string]string{"/tmp": "size=64m"},
				ExtraHosts:    []string{"host.docker.internal:host-gateway"},
				DNS:           []string{"1.1.1.1"},
				LogConfig:     container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "10m"}},
				Mounts: []mount.Mount{
					{Type: mount.TypeVolume, Source: "cache", Target: "/cache"},
				},
				Resources: container.Resources{
					Memory:  512 * 1024 * 1024,
					Ulimits: []*units.Ulimit{{Name: "nofile", Soft: 1024, Hard: 2048}},
				},
				NetworkMode: "stack_default",
			},
		},
		Config: &container.Config{
			Image:        "ghcr.io/acme/web:1.4.2",
			Env:          []string{"A=1", "B=2"},
			Cmd:          []string{"serve", "--port", "80"},
			Entrypoint:   []string{"/entrypoint.sh"},
			User:         "1000:1000",
			WorkingDir:   "/app",
			Hostname:     "web-host",
			StopSignal:   "SIGTERM",
			StopTimeout:  &stopTimeout,
			ExposedPorts: nat.PortSet{"80/tcp": struct{}{}},
			Volumes:      map[string]struct{}{"/data": {}},
			Healthcheck: &container.HealthConfig{
				Test:     []string{"CMD", "true"},
				Interval: time.Second,
				Timeout:  time.Second,
				Retries:  3,
			},
			Labels: map[string]string{
				docker.LabelComposeProject: "stack",
				docker.LabelComposeService: "web",
				"custom":                   "x",
			},
		},
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				"stack_default": {
					Aliases:     []string{"web"},
					DriverOpts:  map[string]string{"opt": "value"},
					IPAMConfig:  &network.EndpointIPAMConfig{IPv4Address: "172.20.0.10"},
					NetworkID:   "net-id",
					EndpointID:  "ep-id",
					Gateway:     "172.20.0.1",
					IPAddress:   "172.20.0.10",
					IPPrefixLen: 24,
					MacAddress:  "aa:bb:cc:dd:ee:ff",
					DNSNames:    []string{"web"},
				},
				"bridge": {
					Gateway:   "172.17.0.1",
					IPAddress: "172.17.0.2",
				},
			},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeVolume, Name: "data", Destination: "/data", RW: true},
			{Type: mount.TypeVolume, Name: "cache", Destination: "/cache", RW: true},
			{Type: mount.TypeBind, Source: "/host/cfg", Destination: "/cfg", RW: false},
			{Type: mount.TypeVolume, Name: "anon123", Destination: "/anon", RW: false},
			{Type: mount.TypeTmpfs, Destination: "/tmp", RW: true},
		},
	}
}

func TestBuildCreateSpecPreservesConfiguration(t *testing.T) {
	inspect := plannerFixture()
	plan, err := BuildCreateSpec(inspect)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if plan.Name != "web" {
		t.Fatalf("name = %q", plan.Name)
	}
	if plan.Config.Image != "ghcr.io/acme/web:1.4.2" {
		t.Fatalf("image = %q", plan.Config.Image)
	}
	if len(plan.Config.Env) != 2 || plan.Config.Env[0] != "A=1" {
		t.Fatalf("env = %v", plan.Config.Env)
	}
	if plan.Config.User != "1000:1000" || plan.Config.WorkingDir != "/app" {
		t.Fatalf("user/workdir = %q %q", plan.Config.User, plan.Config.WorkingDir)
	}
	if plan.Config.Labels["custom"] != "x" {
		t.Fatalf("labels = %v", plan.Config.Labels)
	}
	if plan.Config.Healthcheck == nil || len(plan.Config.Healthcheck.Test) != 2 {
		t.Fatalf("healthcheck = %+v", plan.Config.Healthcheck)
	}
	if plan.HostConfig.Privileged != true || len(plan.HostConfig.CapAdd) != 1 {
		t.Fatalf("privileged/caps = %v %v", plan.HostConfig.Privileged, plan.HostConfig.CapAdd)
	}
	if plan.HostConfig.Resources.Memory != 512*1024*1024 {
		t.Fatalf("memory = %d", plan.HostConfig.Resources.Memory)
	}
	if plan.HostConfig.LogConfig.Type != "json-file" {
		t.Fatalf("log config = %+v", plan.HostConfig.LogConfig)
	}
	if len(plan.HostConfig.Binds) != 2 {
		t.Fatalf("binds = %v", plan.HostConfig.Binds)
	}
	if plan.HostConfig.ContainerIDFile != "" {
		t.Fatalf("container id file = %q", plan.HostConfig.ContainerIDFile)
	}

	targets := make(map[string]mount.Mount)
	for _, item := range plan.HostConfig.Mounts {
		if _, exists := targets[item.Target]; exists {
			t.Fatalf("duplicate mount target %q", item.Target)
		}
		targets[item.Target] = item
	}
	if _, ok := targets["/cache"]; !ok {
		t.Fatalf("cache mount lost: %+v", plan.HostConfig.Mounts)
	}
	if _, ok := targets["/data"]; !ok {
		t.Fatalf("named volume lost: %+v", plan.HostConfig.Mounts)
	}
	if _, ok := targets["/anon"]; !ok {
		t.Fatalf("anonymous volume lost: %+v", plan.HostConfig.Mounts)
	}
	if _, ok := targets["/cfg"]; ok {
		t.Fatalf("bind mount duplicated: %+v", plan.HostConfig.Mounts)
	}
	if _, ok := targets["/tmp"]; ok {
		t.Fatalf("tmpfs must stay in HostConfig.Tmpfs: %+v", plan.HostConfig.Mounts)
	}
	if targets["/anon"].ReadOnly != true {
		t.Fatal("anonymous volume read-only flag lost")
	}

	if plan.Networking == nil || len(plan.Networking.EndpointsConfig) != 2 {
		t.Fatalf("networking = %+v", plan.Networking)
	}
	stack := plan.Networking.EndpointsConfig["stack_default"]
	if stack == nil || stack.IPAMConfig == nil || stack.IPAMConfig.IPv4Address != "172.20.0.10" {
		t.Fatalf("static ip lost: %+v", stack)
	}
	if len(stack.Aliases) != 1 || stack.Aliases[0] != "web" || stack.DriverOpts["opt"] != "value" {
		t.Fatalf("endpoint settings lost: %+v", stack)
	}
	if stack.NetworkID != "" || stack.EndpointID != "" || stack.IPAddress != "" ||
		stack.Gateway != "" || stack.MacAddress != "" || stack.DNSNames != nil {
		t.Fatalf("operational endpoint fields not cleaned: %+v", stack)
	}
	if plan.HostConfig.NetworkMode != "stack_default" {
		t.Fatalf("network mode = %q", plan.HostConfig.NetworkMode)
	}
}

func TestBuildCreateSpecDeepCopies(t *testing.T) {
	inspect := plannerFixture()
	plan, err := BuildCreateSpec(inspect)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	plan.Config.Env[0] = "CHANGED"
	plan.HostConfig.CapAdd[0] = "CHANGED"
	plan.HostConfig.Mounts[0].Target = "/changed"
	plan.Networking.EndpointsConfig["stack_default"].Aliases[0] = "changed"

	if inspect.Config.Env[0] != "A=1" {
		t.Fatal("source config mutated")
	}
	if inspect.HostConfig.CapAdd[0] != "NET_ADMIN" {
		t.Fatal("source host config mutated")
	}
	if inspect.HostConfig.Mounts[0].Target != "/cache" {
		t.Fatal("source mounts mutated")
	}
	if inspect.NetworkSettings.Networks["stack_default"].Aliases[0] != "web" {
		t.Fatal("source networking mutated")
	}
}

func TestStaticNetworks(t *testing.T) {
	inspect := plannerFixture()
	got := StaticNetworks(inspect)
	if len(got) != 1 || got[0] != "stack_default" {
		t.Fatalf("static networks = %v", got)
	}

	inspect.NetworkSettings.Networks["stack_default"].IPAMConfig = nil
	if got := StaticNetworks(inspect); len(got) != 0 {
		t.Fatalf("static networks = %v", got)
	}
}

func TestBuildCreateSpecUnsupported(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*container.InspectResponse)
	}{
		{
			name:   "auto remove",
			mutate: func(inspect *container.InspectResponse) { inspect.HostConfig.AutoRemove = true },
		},
		{
			name: "swarm service",
			mutate: func(inspect *container.InspectResponse) {
				inspect.Config.Labels["com.docker.swarm.service.id"] = "service"
			},
		},
		{
			name:   "container network mode",
			mutate: func(inspect *container.InspectResponse) { inspect.HostConfig.NetworkMode = "container:abc" },
		},
		{
			name:   "missing base",
			mutate: func(inspect *container.InspectResponse) { inspect.ContainerJSONBase = nil },
		},
		{
			name:   "empty name",
			mutate: func(inspect *container.InspectResponse) { inspect.Name = "/" },
		},
		{
			name:   "empty image",
			mutate: func(inspect *container.InspectResponse) { inspect.Config.Image = " " },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inspect := plannerFixture()
			tt.mutate(&inspect)

			_, err := BuildCreateSpec(inspect)
			if err == nil {
				t.Fatal("expected error")
			}
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("error = %v, want ErrUnsupported", err)
			}
		})
	}
}

func TestBuildCreateSpecNoNetworks(t *testing.T) {
	inspect := plannerFixture()
	inspect.NetworkSettings = nil

	plan, err := BuildCreateSpec(inspect)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if plan.Networking != nil {
		t.Fatalf("networking = %+v", plan.Networking)
	}
}

func TestBackupContainerName(t *testing.T) {
	started := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	got := backupContainerName("web", started)
	if len(got) <= len("web") || got[:3] != "web" {
		t.Fatalf("backup name = %q", got)
	}

	long := make([]byte, 240)
	for i := range long {
		long[i] = 'a'
	}
	got = backupContainerName(string(long), started)
	if len(got) > 200 {
		t.Fatalf("backup name too long: %d", len(got))
	}
}
