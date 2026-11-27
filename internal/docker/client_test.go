package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	dockerclient "github.com/docker/docker/client"
)

func TestBatchInspectBoundsConcurrency(t *testing.T) {
	const (
		count   = 24
		workers = 4
	)
	var active, peak int32
	results := batchInspect(context.Background(), count, workers, func(_ context.Context, index int) (int, error) {
		current := atomic.AddInt32(&active, 1)
		for {
			observed := atomic.LoadInt32(&peak)
			if current <= observed || atomic.CompareAndSwapInt32(&peak, observed, current) {
				break
			}
		}
		time.Sleep(2 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		return index, nil
	})

	if len(results) != count {
		t.Fatalf("results = %d, want %d", len(results), count)
	}
	for index, result := range results {
		if result.err != nil || result.value != index {
			t.Fatalf("result[%d] = %+v", index, result)
		}
	}
	if peak < 2 {
		t.Fatalf("peak concurrency = %d, want at least 2", peak)
	}
	if peak > workers {
		t.Fatalf("peak concurrency = %d, want at most %d", peak, workers)
	}
}

func TestBatchInspectStopsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var called atomic.Bool
	results := batchInspect(ctx, 2, 2, func(context.Context, int) (int, error) {
		called.Store(true)
		return 0, nil
	})
	if called.Load() {
		t.Fatal("inspect called after cancellation")
	}
	for index, result := range results {
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("result[%d] error = %v, want context.Canceled", index, result.err)
		}
	}
}

func TestListInspectsContainersConcurrently(t *testing.T) {
	const count = 12
	summaries := make([]container.Summary, 0, count)
	for index := 0; index < count; index++ {
		summaries = append(summaries, container.Summary{
			ID:      fmt.Sprintf("container-%02d", index),
			ImageID: "sha256:shared-image",
		})
	}

	var active, peak, imageCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1.41/containers/json":
			_ = json.NewEncoder(w).Encode(summaries)
		case strings.HasPrefix(r.URL.Path, "/v1.41/containers/"):
			current := atomic.AddInt32(&active, 1)
			for {
				observed := atomic.LoadInt32(&peak)
				if current <= observed || atomic.CompareAndSwapInt32(&peak, observed, current) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			atomic.AddInt32(&active, -1)
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1.41/containers/"), "/json")
			_ = json.NewEncoder(w).Encode(container.InspectResponse{
				ContainerJSONBase: &container.ContainerJSONBase{
					ID:         id,
					Name:       "/" + id,
					Image:      "sha256:shared-image",
					State:      &container.State{Status: container.StateRunning, Running: true},
					HostConfig: &container.HostConfig{},
				},
				Config:          &container.Config{Image: "example:latest"},
				NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{}},
			})
		case strings.HasPrefix(r.URL.Path, "/v1.41/images/"):
			atomic.AddInt32(&imageCalls, 1)
			_ = json.NewEncoder(w).Encode(image.InspectResponse{
				ID:          "sha256:shared-image",
				RepoDigests: []string{"example@sha256:" + strings.Repeat("a", 64)},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cli, err := dockerclient.NewClientWithOpts(
		dockerclient.WithHost("tcp://"+server.Listener.Addr().String()),
		dockerclient.WithVersion("1.41"),
	)
	if err != nil {
		t.Fatalf("create docker client: %v", err)
	}
	defer cli.Close()
	adapter := &Client{cli: cli, log: slog.Default()}

	containers, err := adapter.List(context.Background())
	if err != nil {
		t.Fatalf("list containers: %v", err)
	}
	if len(containers) != count {
		t.Fatalf("containers = %d, want %d", len(containers), count)
	}
	if peak < 2 {
		t.Fatalf("peak concurrency = %d, want at least 2", peak)
	}
	if peak > listInspectWorkers {
		t.Fatalf("peak concurrency = %d, want at most %d", peak, listInspectWorkers)
	}
	if imageCalls != 1 {
		t.Fatalf("image inspect calls = %d, want 1", imageCalls)
	}
	if containers[0].RepoDigests[0] != "example@sha256:"+strings.Repeat("a", 64) {
		t.Fatalf("repo digests = %v", containers[0].RepoDigests)
	}
}
