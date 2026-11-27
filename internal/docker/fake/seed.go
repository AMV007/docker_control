package fake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
)

const (
	demoWebImage    = "ghcr.io/acme/storefront:latest"
	demoAPIImage    = "ghcr.io/acme/api:2.4.1"
	demoDBImage     = "postgres:17"
	demoWorkerImage = "ghcr.io/acme/worker:1.8"
	demoMailerImage = "registry.example.com/acme/mailer:1.2"
)

type demoImage struct {
	ref         string
	id          string
	digest      string
	remoteID    string
	remote      string
	checkFailed string
}

var demoImages = []demoImage{
	{
		ref:      demoWebImage,
		id:       digestID("storefront-local"),
		digest:   repoDigest(demoWebImage, "storefront-local"),
		remoteID: digestID("storefront-remote"),
		remote:   digestID("storefront-remote"),
	},
	{
		ref:    demoAPIImage,
		id:     digestID("api-current"),
		digest: repoDigest(demoAPIImage, "api-current"),
	},
	{
		ref:    demoDBImage,
		id:     digestID("postgres-current"),
		digest: repoDigest(demoDBImage, "postgres-current"),
	},
	{
		ref:      demoWorkerImage,
		id:       digestID("worker-local"),
		digest:   repoDigest(demoWorkerImage, "worker-local"),
		remoteID: digestID("worker-remote"),
		remote:   digestID("worker-remote"),
	},
	{
		ref:         demoMailerImage,
		id:          digestID("mailer-current"),
		digest:      repoDigest(demoMailerImage, "mailer-current"),
		checkFailed: "unauthorized: authentication required for registry.example.com",
	},
}

// Seed returns a fake engine populated with a realistic demo fleet.
func Seed() *Engine {
	engine := New()
	now := time.Now().UTC()

	for _, image := range demoImages {
		remoteID := image.remoteID
		remote := image.remote
		if remoteID == "" {
			remoteID = image.id
			remote = image.id
		}
		engine.SetPull(image.ref, docker.PullResult{
			ImageID:     remoteID,
			RepoDigests: []string{repoDigestFor(image.ref, remote)},
		}, nil)
	}

	web := demoContainer("storefront-web", demoWebImage, demoImages[0].id, now.Add(-40*24*time.Hour), "storefront", "web", true)
	web.Mounts = []container.MountPoint{
		{Type: mount.TypeBind, Source: "/volume1/docker/storefront", Destination: "/app", RW: true},
	}
	web.NetworkSettings.Networks["storefront_default"] = &network.EndpointSettings{Aliases: []string{"web"}}
	web.NetworkSettings.Ports = nat.PortMap{
		"3000/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "3000"}},
	}
	web.HostConfig.PortBindings = nat.PortMap{
		"3000/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "3000"}},
	}
	web.Config.ExposedPorts = nat.PortSet{"3000/tcp": struct{}{}}
	engine.AddContainer(web, []string{demoImages[0].digest})

	api := demoContainer("storefront-api", demoAPIImage, demoImages[1].id, now.Add(-12*24*time.Hour), "storefront", "api", true)
	api.Mounts = []container.MountPoint{
		{Type: mount.TypeVolume, Name: "storefront_api_data", Destination: "/data", RW: true},
	}
	api.NetworkSettings.Networks["storefront_default"] = &network.EndpointSettings{Aliases: []string{"api"}}
	api.NetworkSettings.Ports = nat.PortMap{
		"8080/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
	}
	api.HostConfig.PortBindings = nat.PortMap{
		"8080/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
	}
	api.Config.ExposedPorts = nat.PortSet{"8080/tcp": struct{}{}}
	engine.AddContainer(api, []string{demoImages[1].digest})

	db := demoContainer("storefront-db", demoDBImage, demoImages[2].id, now.Add(-30*24*time.Hour), "storefront", "db", false)
	db.Mounts = []container.MountPoint{
		{Type: mount.TypeVolume, Name: "storefront_db_data", Destination: "/var/lib/postgresql/data", RW: true},
	}
	db.NetworkSettings.Networks["storefront_default"] = &network.EndpointSettings{Aliases: []string{"db"}}
	db.Config.ExposedPorts = nat.PortSet{"5432/tcp": struct{}{}}
	engine.AddContainer(db, []string{demoImages[2].digest})

	worker := demoContainer("worker", demoWorkerImage, demoImages[3].id, now.Add(-8*24*time.Hour), "", "", true)
	worker.Mounts = []container.MountPoint{
		{Type: mount.TypeVolume, Name: "worker_cache", Destination: "/cache", RW: true},
	}
	engine.AddContainer(worker, []string{demoImages[3].digest})

	mailer := demoContainer("mailer", demoMailerImage, demoImages[4].id, now.Add(-90*24*time.Hour), "", "", false)
	mailer.HostConfig.AutoRemove = true
	mailer.Config.Labels[model.LabelAutoUpdate] = "true"
	engine.AddContainer(mailer, []string{demoImages[4].digest})

	engine.SetWaitError("worker", fmt.Errorf("container worker failed its health check: HTTP 502 from /healthz"))
	return engine
}

// DemoCheck returns deterministic registry results for the seeded fleet.
func DemoCheck(_ context.Context, image string, localDigests []string, _ []model.RegistryCredential) model.CheckResult {
	result := model.CheckResult{CheckedAt: time.Now().UTC()}
	entry, ok := demoImageFor(image)
	if !ok {
		result.Status = model.UpdateCheckFailed
		result.Error = fmt.Sprintf("demo registry has no metadata for %s", image)
		return result
	}
	if entry.checkFailed != "" {
		result.Status = model.UpdateCheckFailed
		result.Error = entry.checkFailed
		return result
	}

	remote := entry.remote
	if remote == "" {
		remote = entry.id
	}
	result.RemoteDigest = remote

	local := docker.SelectRepoDigest(localDigests, image)
	if local == "" {
		result.Status = model.UpdateLocal
		result.Error = "the local image has no repository digest"
		return result
	}
	if local == remote {
		result.Status = model.UpdateUpToDate
		return result
	}
	result.Status = model.UpdateAvailable
	return result
}

func demoContainer(name, image, id string, created time.Time, project, service string, health bool) container.InspectResponse {
	labels := map[string]string{}
	networkName := "bridge"
	if project != "" {
		labels["com.docker.compose.project"] = project
		labels["com.docker.compose.service"] = service
		networkName = project + "_default"
	}
	state := &container.State{Status: container.StateRunning, Running: true}
	config := &container.Config{
		Image:  image,
		Labels: labels,
	}
	hostConfig := &container.HostConfig{
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
	}
	if health {
		config.Healthcheck = &container.HealthConfig{
			Test:     []string{"CMD-SHELL", "wget -qO- http://127.0.0.1/healthz || exit 1"},
			Interval: 10 * time.Second,
			Timeout:  3 * time.Second,
			Retries:  3,
		}
		state.Health = &container.Health{Status: container.Healthy}
	}
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:         id,
			Name:       "/" + name,
			Image:      id,
			Created:    created.Format(time.RFC3339Nano),
			State:      state,
			HostConfig: hostConfig,
		},
		Config: config,
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{networkName: {}},
		},
	}
}

func demoImageFor(image string) (demoImage, bool) {
	for _, entry := range demoImages {
		if entry.ref == image {
			return entry, true
		}
	}
	return demoImage{}, false
}

func digestID(label string) string {
	sum := sha256.Sum256([]byte("dockup-demo:" + label))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func repoDigest(ref, label string) string {
	return repoDigestFor(ref, digestID(label))
}

func repoDigestFor(ref, digest string) string {
	repository := ref
	if colon := strings.LastIndex(ref, ":"); colon > strings.LastIndex(ref, "/") {
		repository = ref[:colon]
	}
	return repository + "@" + digest
}
