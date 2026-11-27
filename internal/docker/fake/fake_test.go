package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"

	"github.com/maxim/dockup/internal/docker"
)

func TestEngineListAndInspect(t *testing.T) {
	engine := New()
	inspect := SimpleContainer("web", "ghcr.io/acme/web:1.4.2", true)
	inspect.Config.Labels["com.docker.compose.project"] = "stack"
	inspect.Config.Labels["com.docker.compose.service"] = "web"
	engine.AddContainer(inspect, []string{"ghcr.io/acme/web@sha256:abc"})

	list, err := engine.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("list len = %d", len(list))
	}
	got := list[0]
	if got.Name != "web" || got.Tag != "1.4.2" || got.Project != "stack" || got.Service != "web" {
		t.Fatalf("mapped container = %+v", got)
	}
	if len(got.RepoDigests) != 1 {
		t.Fatalf("digests = %v", got.RepoDigests)
	}

	byName, err := engine.Inspect(context.Background(), "web")
	if err != nil {
		t.Fatalf("inspect by name: %v", err)
	}
	byID, err := engine.Inspect(context.Background(), byName.ID)
	if err != nil {
		t.Fatalf("inspect by id: %v", err)
	}
	if byID.Name != "/web" {
		t.Fatalf("name = %q", byID.Name)
	}

	byName.Name = "/changed"
	stored, _ := engine.Get("web")
	if stored.Name != "/web" {
		t.Fatal("stored container was mutated through the returned inspect")
	}
}

func TestEnginePull(t *testing.T) {
	engine := New()
	if _, err := engine.Pull(context.Background(), "nginx:latest", nil); err == nil {
		t.Fatal("expected missing behavior error")
	}

	want := docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@sha256:new"}}
	engine.SetPull("nginx:latest", want, nil)
	got, err := engine.Pull(context.Background(), "nginx:latest", nil)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if got.ImageID != want.ImageID || len(got.RepoDigests) != 1 {
		t.Fatalf("pull result = %+v", got)
	}

	engine.SetPull("bad:latest", docker.PullResult{}, errors.New("denied"))
	if _, err := engine.Pull(context.Background(), "bad:latest", nil); err == nil {
		t.Fatal("expected pull error")
	}
}

func TestEngineLifecycle(t *testing.T) {
	ctx := context.Background()
	engine := New()
	old := SimpleContainer("web", "nginx:1.27", true)
	old.ID = "old-id"
	engine.AddContainer(old, []string{"nginx@sha256:old"})

	engine.SetPull("nginx:1.28", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@sha256:new"}}, nil)
	if _, err := engine.Pull(ctx, "nginx:1.28", nil); err != nil {
		t.Fatalf("pull: %v", err)
	}

	if err := engine.Rename(ctx, "old-id", "web-old"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	spec := docker.CreateSpec{
		Name:       "web",
		Config:     &container.Config{Image: "nginx:1.28", Env: []string{"A=1"}},
		HostConfig: &container.HostConfig{},
		Networking: &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{"bridge": {}}},
	}
	id, err := engine.Create(ctx, spec)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := engine.Start(ctx, id); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := engine.WaitHealthy(ctx, id, 0, 0); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if err := engine.Remove(ctx, "old-id", false); err != nil {
		t.Fatalf("remove: %v", err)
	}

	newInspect, ok := engine.Get("web")
	if !ok {
		t.Fatal("new container not found")
	}
	if newInspect.Image != "sha256:new" {
		t.Fatalf("new image = %q", newInspect.Image)
	}
	digests, err := engine.ImageDigests(ctx, newInspect.Image)
	if err != nil {
		t.Fatalf("image digests: %v", err)
	}
	if len(digests) != 1 || digests[0] != "nginx@sha256:new" {
		t.Fatalf("image digests = %v", digests)
	}
	if _, ok := engine.Get("web-old"); ok {
		t.Fatal("old container still exists")
	}
	if _, ok := engine.Get("old-id"); ok {
		t.Fatal("old container still resolvable by id")
	}

	created, ok := engine.LastCreateSpec()
	if !ok || created.Name != "web" || created.Config.Image != "nginx:1.28" {
		t.Fatalf("last create = %+v ok=%v", created, ok)
	}
	if len(created.Config.Env) != 1 || created.Config.Env[0] != "A=1" {
		t.Fatalf("env = %v", created.Config.Env)
	}

	calls := engine.Calls()
	if len(calls) < 5 {
		t.Fatalf("calls = %v", calls)
	}
}

func TestEngineCreateConflictAndErrors(t *testing.T) {
	ctx := context.Background()
	engine := New()
	engine.AddContainer(SimpleContainer("web", "nginx", true), nil)

	spec := docker.CreateSpec{
		Name:       "web",
		Config:     &container.Config{Image: "nginx:new"},
		HostConfig: &container.HostConfig{},
	}
	if _, err := engine.Create(ctx, spec); err == nil {
		t.Fatal("expected name conflict")
	}

	engine.SetCreateError(errors.New("create failed"))
	spec.Name = "other"
	if _, err := engine.Create(ctx, spec); err == nil {
		t.Fatal("expected create error")
	}

	engine.SetCreateError(nil)
	engine.SetStartError(errors.New("start failed"))
	id, err := engine.Create(ctx, spec)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := engine.Start(ctx, id); err == nil {
		t.Fatal("expected start error")
	}

	engine.SetWaitError("other", errors.New("unhealthy"))
	if err := engine.WaitHealthy(ctx, id, 0, 0); err == nil {
		t.Fatal("expected wait error")
	}
}

func TestEngineInspectNotFound(t *testing.T) {
	engine := New()
	if _, err := engine.Inspect(context.Background(), "missing"); err == nil {
		t.Fatal("expected error")
	}
	if err := engine.Stop(context.Background(), "missing", nil); err == nil {
		t.Fatal("expected stop error")
	}
	if err := engine.Rename(context.Background(), "missing", "x"); err == nil {
		t.Fatal("expected rename error")
	}
}

func TestSimpleContainerDefaults(t *testing.T) {
	inspect := SimpleContainer("db", "postgres:17", false)
	engine := New()
	engine.AddContainer(inspect, []string{"postgres@sha256:x"})

	got, ok := engine.Get("db")
	if !ok {
		t.Fatal("container not found")
	}
	if got.State.Running || got.State.Status != container.StateExited {
		t.Fatalf("state = %+v", got.State)
	}
	if got.HostConfig.RestartPolicy.Name != container.RestartPolicyUnlessStopped {
		t.Fatalf("restart policy = %q", got.HostConfig.RestartPolicy.Name)
	}
}
