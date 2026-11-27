package fake

import (
	"context"
	"testing"

	"github.com/maxim/dockup/internal/model"
)

func TestSeedDemoFleet(t *testing.T) {
	ctx := context.Background()
	engine := Seed()

	containers, err := engine.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(containers) != 5 {
		t.Fatalf("containers = %d, want 5", len(containers))
	}

	byName := map[string]model.Container{}
	for _, container := range containers {
		byName[container.Name] = container
	}
	web, ok := byName["storefront-web"]
	if !ok {
		t.Fatal("storefront-web is missing")
	}
	if web.Project != "storefront" || web.Service != "web" || web.Image != demoWebImage {
		t.Fatalf("web = %+v", web)
	}
	if web.State != "running" || web.Health != "healthy" || len(web.Ports) != 1 || len(web.Mounts) != 1 {
		t.Fatalf("web details = %+v", web)
	}

	wantChecks := map[string]model.UpdateStatus{
		"storefront-web": model.UpdateAvailable,
		"storefront-api": model.UpdateUpToDate,
		"storefront-db":  model.UpdateUpToDate,
		"worker":         model.UpdateAvailable,
		"mailer":         model.UpdateCheckFailed,
	}
	for name, want := range wantChecks {
		container := byName[name]
		check := DemoCheck(ctx, container.Image, container.RepoDigests, nil)
		if check.Status != want {
			t.Fatalf("%s check = %q (%s), want %q", name, check.Status, check.Error, want)
		}
	}

	pulled, err := engine.Pull(ctx, demoWebImage, nil)
	if err != nil {
		t.Fatalf("pull web: %v", err)
	}
	if pulled.ImageID == web.ImageID {
		t.Fatal("web remote image should differ from the local image")
	}
	if len(pulled.RepoDigests) != 1 {
		t.Fatalf("web pull digests = %v", pulled.RepoDigests)
	}
}

func TestSeedDemoWorkerHealthFailure(t *testing.T) {
	engine := Seed()
	if err := engine.WaitHealthy(context.Background(), "worker", 0, 0); err == nil {
		t.Fatal("worker health check should fail to exercise rollback")
	}
}
