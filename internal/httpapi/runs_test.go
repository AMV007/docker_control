package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
	runmgr "github.com/maxim/dockup/internal/run"
	"github.com/maxim/dockup/internal/updater"
)

func enableRuns(cfg *Config, checker runmgr.CheckFunc) *runmgr.Manager {
	manager := runmgr.New(runmgr.Config{
		Engine:  cfg.Engine,
		Store:   cfg.Store,
		Updater: updater.New(cfg.Engine, cfg.Store, cfg.Logger),
		Checker: checker,
		Logger:  cfg.Logger,
		Context: context.Background(),
	})
	cfg.Runs = manager
	return manager
}

func waitHTTPRun(t *testing.T, api *testAPI, cookie *http.Cookie, id string) model.Run {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec := api.request(t, http.MethodGet, "/api/runs/"+id, nil, withCookie(cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("run status = %d: %s", rec.Code, rec.Body.String())
		}
		var snapshot model.Run
		if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
			t.Fatalf("decode run: %v", err)
		}
		if snapshot.State != model.RunRunning {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s did not finish", id)
	return model.Run{}
}

func TestRunEndpoints(t *testing.T) {
	api := newTestAPI(t, func(cfg *Config) {
		enableRuns(cfg, func(_ context.Context, image string, _ []string, _ []model.RegistryCredential) model.CheckResult {
			if image == "nginx:1.25" {
				return model.CheckResult{Status: model.UpdateAvailable, RemoteDigest: "sha256:remote"}
			}
			return model.CheckResult{Status: model.UpdateUpToDate}
		})
	})
	seedContainers(t, api)
	cookie := api.setup(t)
	api.engine.SetPull("nginx:1.25", docker.PullResult{
		ImageID:     "sha256:new",
		RepoDigests: []string{"nginx@sha256:" + strings.Repeat("e", 64)},
	}, nil)

	rec := api.request(t, http.MethodPost, "/api/containers/web/check", nil, withCookie(cookie))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("check start: %d %s", rec.Code, rec.Body.String())
	}
	var started model.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode started: %v", err)
	}
	finished := waitHTTPRun(t, api, cookie, started.ID)
	if finished.State != model.RunFinished || finished.Summary.Outdated != 1 {
		t.Fatalf("check run = %+v", finished)
	}
	rec = api.request(t, http.MethodGet, "/api/overview", nil, withCookie(cookie))
	overview := decodeBody[overviewResponse](t, rec)
	if overview.LastRun == nil || overview.LastRun.Trigger != model.TriggerManual ||
		overview.LastRun.Kind != model.RunCheck || overview.LastRun.Summary.Outdated != 1 {
		t.Fatalf("last run = %+v", overview.LastRun)
	}

	rec = api.request(t, http.MethodPost, "/api/update-all", nil, withCookie(cookie))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("update-all: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode update run: %v", err)
	}
	finished = waitHTTPRun(t, api, cookie, started.ID)
	if finished.Summary.Updated != 1 || finished.Summary.Outdated != 1 {
		t.Fatalf("update run = %+v", finished)
	}
	rec = api.request(t, http.MethodPost, "/api/containers/risky/update", nil, withCookie(cookie))
	if rec.Code != http.StatusConflict {
		t.Fatalf("unsafe update: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPost, "/api/containers/missing/check", nil, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing check: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPost, "/api/run-now", nil,
		func(r *http.Request) { r.AddCookie(cookie); r.Header.Del("X-DockUp-Request") })
	if rec.Code != http.StatusForbidden {
		t.Fatalf("csrf: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodGet, "/api/runs/nope", nil, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing run: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRunBusyHTTP(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	var once sync.Once
	api := newTestAPI(t, func(cfg *Config) {
		enableRuns(cfg, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
			once.Do(func() { close(started) })
			<-release
			return model.CheckResult{Status: model.UpdateUpToDate}
		})
	})
	seedContainers(t, api)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/check", nil, withCookie(cookie))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}
	var checkRun model.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &checkRun); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("run did not start")
	}
	rec = api.request(t, http.MethodPost, "/api/check", nil, withCookie(cookie))
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy: %d %s", rec.Code, rec.Body.String())
	}
	close(release)
	waitHTTPRun(t, api, cookie, checkRun.ID)
}

func TestEventsStream(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	var once sync.Once
	api := newTestAPI(t, func(cfg *Config) {
		enableRuns(cfg, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
			once.Do(func() { close(started) })
			<-release
			return model.CheckResult{Status: model.UpdateUpToDate}
		})
	})
	seedContainers(t, api)
	cookie := api.setup(t)

	server := httptest.NewServer(api.handler)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/events", nil)
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("events request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d", resp.StatusCode)
	}

	rec := api.request(t, http.MethodPost, "/api/check", nil, withCookie(cookie))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("run did not start")
	}

	scanner := bufio.NewScanner(resp.Body)
	seenRunning := false
	seenFinished := false
	var releaseOnce sync.Once
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var snapshot model.Run
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &snapshot); err != nil {
			continue
		}
		if snapshot.State == model.RunRunning {
			seenRunning = true
			releaseOnce.Do(func() { close(release) })
		}
		if snapshot.State == model.RunFinished {
			seenFinished = true
			break
		}
	}
	if !seenRunning || !seenFinished {
		t.Fatalf("events: running=%v finished=%v", seenRunning, seenFinished)
	}
}
