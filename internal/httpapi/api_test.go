package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
)

func seedContainers(t *testing.T, api *testAPI) {
	t.Helper()
	web := fake.SimpleContainer("web", "nginx:1.25", true)
	web.Config.Labels = map[string]string{
		docker.LabelComposeProject: "stack",
		docker.LabelComposeService: "web",
		docker.LabelAutoUpdate:     "true",
	}
	api.engine.AddContainer(web, []string{"nginx@sha256:" + strings.Repeat("a", 64)})

	risky := fake.SimpleContainer("risky", "redis:7", true)
	risky.HostConfig.AutoRemove = true
	risky.Config.Labels = map[string]string{docker.LabelAutoUpdate: "true"}
	api.engine.AddContainer(risky, nil)

	db := fake.SimpleContainer("db", "postgres:16", true)
	api.engine.AddContainer(db, nil)

	if err := api.store.SaveCheck("web", model.CheckResult{
		Status:       model.UpdateAvailable,
		RemoteDigest: "sha256:" + strings.Repeat("b", 64),
		CheckedAt:    time.Date(2026, 11, 27, 7, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("save check: %v", err)
	}
	if err := api.store.SaveCheck("risky", model.CheckResult{
		Status: model.UpdateCheckFailed,
		Error:  "registry unavailable",
	}); err != nil {
		t.Fatalf("save check: %v", err)
	}
	if _, err := api.store.AddHistory(model.HistoryEntry{
		Container:  "web",
		Image:      "nginx:1.25",
		Status:     model.HistorySuccess,
		Trigger:    model.TriggerManual,
		StartedAt:  time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC),
		FinishedAt: time.Date(2026, 11, 26, 3, 1, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("add history: %v", err)
	}
}

func TestContainersListWith200Containers(t *testing.T) {
	api := newTestAPI(t)
	for i := 0; i < 200; i++ {
		name := fmt.Sprintf("container-%03d", i)
		api.engine.AddContainer(fake.SimpleContainer(name, "ghcr.io/acme/app:latest", true), nil)
	}
	cookie := api.setup(t)

	started := time.Now()
	rec := api.request(t, http.MethodGet, "/api/containers", nil, withCookie(cookie))
	elapsed := time.Since(started)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if body := decodeBody[containersResponse](t, rec); len(body.Containers) != 200 {
		t.Fatalf("containers = %d, want 200", len(body.Containers))
	}
	if elapsed > 2*time.Second {
		t.Fatalf("200-container list took %s, want under 2s", elapsed)
	}
	t.Logf("200-container list API: %s", elapsed)
}

func TestContainersAPI(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodGet, "/api/containers", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[containersResponse](t, rec)
	if len(body.Containers) != 3 {
		t.Fatalf("containers = %d", len(body.Containers))
	}
	byName := map[string]model.Container{}
	for _, container := range body.Containers {
		byName[container.Name] = container
	}
	if web := byName["web"]; !web.AutoUpdate || web.PolicySource != model.PolicySourceLabel || web.Check.Status != model.UpdateAvailable {
		t.Fatalf("web = %+v", web)
	}
	if web := byName["web"]; web.LastUpdateAt == nil {
		t.Fatal("web last update is missing")
	}
	if risky := byName["risky"]; risky.AutoUpdate || risky.UnsafeReason == "" || risky.Check.Status != model.UpdateCheckFailed {
		t.Fatalf("risky = %+v", risky)
	}
	if byName["web"].Labels[docker.LabelComposeProject] != "stack" {
		t.Fatalf("labels = %v", byName["web"].Labels)
	}
	if db := byName["db"]; db.Check.Status != model.UpdateUnknown {
		t.Fatalf("unchecked container status = %q", db.Check.Status)
	}

	rec = api.request(t, http.MethodGet, "/api/containers/web", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	detail := decodeBody[containerDetailResponse](t, rec)
	if detail.Container.Name != "web" || len(detail.History) != 1 || detail.Container.Check.Status != model.UpdateAvailable {
		t.Fatalf("detail = %+v", detail)
	}

	rec = api.request(t, http.MethodGet, "/api/containers/missing", nil, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodGet, "/api/containers/bad%24name", nil, withCookie(cookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid name: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEmptyStoredCheckStatus(t *testing.T) {
	api := newTestAPI(t)
	api.engine.AddContainer(fake.SimpleContainer("db", "postgres:16", true), nil)
	if err := api.store.SaveCheck("db", model.CheckResult{}); err != nil {
		t.Fatalf("save check: %v", err)
	}
	cookie := api.setup(t)

	rec := api.request(t, http.MethodGet, "/api/containers", nil, withCookie(cookie))
	body := decodeBody[containersResponse](t, rec)
	if len(body.Containers) != 1 || body.Containers[0].Check.Status != model.UpdateUnknown {
		t.Fatalf("list check = %+v", body.Containers)
	}

	rec = api.request(t, http.MethodGet, "/api/containers/db", nil, withCookie(cookie))
	detail := decodeBody[containerDetailResponse](t, rec)
	if detail.Container.Check.Status != model.UpdateUnknown {
		t.Fatalf("detail check = %+v", detail.Container.Check)
	}
}

func TestContainerPolicyAPI(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodPatch, "/api/containers/db", map[string]any{"autoUpdate": true}, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	if body := decodeBody[policyResponse](t, rec); !body.AutoUpdate || body.Source != model.PolicySourceUI {
		t.Fatalf("policy = %+v", body)
	}
	stored, found, err := api.store.Policy("db")
	if err != nil || !found || !stored.AutoUpdate {
		t.Fatalf("stored policy = %+v, %v, %v", stored, found, err)
	}

	rec = api.request(t, http.MethodPatch, "/api/containers/risky", map[string]any{"autoUpdate": true}, withCookie(cookie))
	if rec.Code != http.StatusConflict {
		t.Fatalf("unsafe: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPatch, "/api/containers/db", map[string]any{}, withCookie(cookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing field: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPatch, "/api/containers/missing", map[string]any{"autoUpdate": true}, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing container: %d %s", rec.Code, rec.Body.String())
	}
}

func TestContainersProblemFlag(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)
	if err := api.store.SaveLastRun(model.LastRun{
		At:       time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC),
		Kind:     model.RunUpdate,
		Trigger:  model.TriggerManual,
		Result:   model.RunResultCompletedWithErrors,
		Problems: []string{"web"},
	}); err != nil {
		t.Fatalf("save last run: %v", err)
	}

	rec := api.request(t, http.MethodGet, "/api/containers", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	byName := map[string]model.Container{}
	for _, container := range decodeBody[containersResponse](t, rec).Containers {
		byName[container.Name] = container
	}
	if !byName["web"].Problem {
		t.Fatalf("web should be marked by last-run problems: %+v", byName["web"])
	}
	if !byName["risky"].Problem {
		t.Fatalf("risky should be marked by its failed check: %+v", byName["risky"])
	}
	if byName["db"].Problem {
		t.Fatalf("db should not be a problem: %+v", byName["db"])
	}
}

func TestOverviewAPI(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)
	next := time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)
	last := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	if err := api.store.SaveSchedulerState(model.SchedulerState{
		LastRunAt:   &last,
		NextRunAt:   &next,
		LastResult:  model.RunResultCompletedWithErrors,
		LastSummary: &model.RunSummary{Checked: 3, Updated: 1, Failed: 1},
	}); err != nil {
		t.Fatalf("save scheduler state: %v", err)
	}
	if err := api.store.SaveLastRun(model.LastRun{
		At:       last,
		Kind:     model.RunCheckUpdate,
		Trigger:  model.TriggerSchedule,
		Result:   model.RunResultCompletedWithErrors,
		Summary:  model.RunSummary{Checked: 3, Updated: 1, Failed: 1},
		Problems: []string{"web"},
	}); err != nil {
		t.Fatalf("save last run: %v", err)
	}

	rec := api.request(t, http.MethodGet, "/api/overview", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[overviewResponse](t, rec)
	if !body.Docker.Connected || body.Docker.Version != "fake" {
		t.Fatalf("docker = %+v", body.Docker)
	}
	if body.Counts.Total != 3 || body.Counts.Enabled != 1 || body.Counts.UpdatesAvailable != 1 || body.Counts.Problems != 2 {
		t.Fatalf("counts = %+v", body.Counts)
	}
	if body.Schedule.NextRunAt == nil || !body.Schedule.NextRunAt.Equal(next) || body.Schedule.LastSummary == nil {
		t.Fatalf("schedule = %+v", body.Schedule)
	}
	if body.LastRun == nil || body.LastRun.Trigger != model.TriggerSchedule || len(body.LastRun.Problems) != 1 {
		t.Fatalf("last run = %+v", body.LastRun)
	}
	if body.Version != "test" || !body.Demo || body.TimeZone != "UTC" {
		t.Fatalf("overview = %+v", body)
	}
}

func TestOverviewProblemsDeduplicate(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)
	if err := api.store.SaveLastRun(model.LastRun{
		At:       time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC),
		Kind:     model.RunCheck,
		Trigger:  model.TriggerManual,
		Result:   model.RunResultCompletedWithErrors,
		Summary:  model.RunSummary{Checked: 3, Failed: 1},
		Problems: []string{"risky"},
	}); err != nil {
		t.Fatalf("save last run: %v", err)
	}

	rec := api.request(t, http.MethodGet, "/api/overview", nil, withCookie(cookie))
	body := decodeBody[overviewResponse](t, rec)
	if body.Counts.Problems != 1 {
		t.Fatalf("problems = %d, want 1", body.Counts.Problems)
	}
}

func TestOverviewFastModeSkipsContainerCounts(t *testing.T) {
	api := newTestAPI(t)
	seedContainers(t, api)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodGet, "/api/overview?containers=false", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[overviewResponse](t, rec)
	if !body.Docker.Connected || body.Docker.Version != "fake" {
		t.Fatalf("docker = %+v", body.Docker)
	}
	if body.Counts.Total != 0 || body.Counts.Enabled != 0 || body.Counts.Problems != 0 {
		t.Fatalf("fast overview counts should be empty: %+v", body.Counts)
	}
}

func TestSettingsAPI(t *testing.T) {
	api := newTestAPI(t)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodGet, "/api/settings", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("get settings: %d %s", rec.Code, rec.Body.String())
	}

	settings := model.DefaultSettings()
	settings.Notifications.Telegram = model.TelegramChannel{Enabled: true, Token: "telegram-secret", ChatID: "42"}
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: "https://example.com/hook", Secret: "webhook-secret"}
	settings.Registries = []model.RegistryCredential{{Host: "registry.example.com", Username: "user", Password: "registry-secret"}}
	rec = api.request(t, http.MethodPut, "/api/settings", settings, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("put settings: %d %s", rec.Code, rec.Body.String())
	}
	masked := decodeBody[model.Settings](t, rec)
	if masked.Notifications.Telegram.Token != model.MaskedSecret || masked.Notifications.Webhook.Secret != model.MaskedSecret {
		t.Fatalf("secrets not masked: %+v", masked.Notifications)
	}
	if masked.Registries[0].Password != model.MaskedSecret {
		t.Fatalf("registry password not masked: %+v", masked.Registries)
	}

	settings.Notifications.Telegram.Token = ""
	settings.Notifications.Webhook.Secret = ""
	settings.Registries[0].Password = ""
	rec = api.request(t, http.MethodPut, "/api/settings", settings, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("put blank secrets: %d %s", rec.Code, rec.Body.String())
	}
	stored, err := api.store.Settings()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if stored.Notifications.Telegram.Token != "telegram-secret" || stored.Notifications.Webhook.Secret != "webhook-secret" || stored.Registries[0].Password != "registry-secret" {
		t.Fatalf("blank secrets cleared: %+v", stored)
	}

	invalid := settings
	invalid.Schedule.Mode = model.ScheduleInterval
	invalid.Schedule.IntervalHours = 0
	rec = api.request(t, http.MethodPut, "/api/settings", invalid, withCookie(cookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid settings: %d %s", rec.Code, rec.Body.String())
	}
	if fields := decodeBody[errorResponse](t, rec).Fields; fields["schedule.intervalHours"] == "" {
		t.Fatalf("missing field error: %s", rec.Body.String())
	}
}

func TestSettingsTestEndpoint(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	api := newTestAPI(t, func(cfg *Config) {
		cfg.Notifier = notify.New(cfg.Store.Settings, slog.New(slog.NewTextHandler(io.Discard, nil)),
			notify.WithHTTPClient(server.Client()))
		settings := model.DefaultSettings()
		settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: server.URL}
		if err := cfg.Store.SaveSettings(settings); err != nil {
			t.Fatalf("save settings: %v", err)
		}
	})
	cookie := api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/settings/test/webhook", nil, withCookie(cookie))
	if rec.Code != http.StatusOK || requests != 1 {
		t.Fatalf("test webhook: %d %s, requests=%d", rec.Code, rec.Body.String(), requests)
	}
	rec = api.request(t, http.MethodPost, "/api/settings/test/pager", nil, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown channel: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHistoryAPI(t *testing.T) {
	api := newTestAPI(t)
	cookie := api.setup(t)

	base := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	for i, status := range []model.HistoryStatus{model.HistorySuccess, model.HistoryFailed, model.HistoryRolledBack} {
		if _, err := api.store.AddHistory(model.HistoryEntry{
			Container:  "app",
			Image:      "app:1",
			Status:     status,
			Trigger:    model.TriggerSchedule,
			StartedAt:  base.Add(time.Duration(i) * time.Hour),
			FinishedAt: base.Add(time.Duration(i)*time.Hour + time.Minute),
		}); err != nil {
			t.Fatalf("add history: %v", err)
		}
	}

	rec := api.request(t, http.MethodGet, "/api/history?limit=2", nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("history: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[historyResponse](t, rec)
	if body.Total != 3 || len(body.Entries) != 2 || body.Entries[0].Status != model.HistoryRolledBack {
		t.Fatalf("history = %+v", body)
	}
	entryID := body.Entries[0].ID

	rec = api.request(t, http.MethodGet, "/api/history?status=failed", nil, withCookie(cookie))
	if body := decodeBody[historyResponse](t, rec); body.Total != 1 || body.Entries[0].Status != model.HistoryFailed {
		t.Fatalf("filtered = %+v", body)
	}
	rec = api.request(t, http.MethodGet, "/api/history?status=bogus", nil, withCookie(cookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodGet, "/api/history/"+strconv.FormatUint(entryID, 10), nil, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("entry: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodGet, "/api/history/999999", nil, withCookie(cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing entry: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegistryTestAPI(t *testing.T) {
	var captured []model.RegistryCredential
	api := newTestAPI(t, func(cfg *Config) {
		cfg.RegistryCheck = func(_ context.Context, image string, _ []string, credentials []model.RegistryCredential) model.CheckResult {
			captured = append([]model.RegistryCredential(nil), credentials...)
			if image != "registry.example.com/team/app:1" {
				return model.CheckResult{Status: model.UpdateCheckFailed, Error: "unexpected image"}
			}
			return model.CheckResult{Status: model.UpdateAvailable, RemoteDigest: "sha256:remote"}
		}
	})
	cookie := api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/registries/test", map[string]any{
		"image":    "registry.example.com/team/app:1",
		"host":     "registry.example.com",
		"username": "user",
		"password": "pass",
	}, withCookie(cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("registry test: %d %s", rec.Code, rec.Body.String())
	}
	result := decodeBody[registryTestResponse](t, rec)
	if !result.OK || result.Status != model.UpdateAvailable || result.RemoteDigest != "sha256:remote" {
		t.Fatalf("result = %+v", result)
	}
	if len(captured) != 1 || captured[0].Password != "pass" {
		t.Fatalf("credentials = %+v", captured)
	}

	rec = api.request(t, http.MethodPost, "/api/registries/test", map[string]any{"image": ""}, withCookie(cookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing image: %d %s", rec.Code, rec.Body.String())
	}
}
