package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/model"
)

var testNow = time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func staticSettings(settings model.Settings) SettingsSource {
	return func() (model.Settings, error) { return settings, nil }
}

func installedEvent() Event {
	return Event{
		Type:    EventUpdateInstalled,
		Trigger: model.TriggerSchedule,
		Summary: model.RunSummary{Checked: 2, Updated: 1, UpToDate: 1},
		Containers: []ContainerEvent{
			{Name: "nginx", Status: string(model.HistorySuccess)},
		},
		At: testNow,
	}
}

func TestTelegramDelivery(t *testing.T) {
	var (
		path string
		body map[string]any
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Telegram = model.TelegramChannel{
		Enabled: true,
		Token:   "secret-token",
		ChatID:  "12345",
	}
	settings.Notifications.Events.Installed = true

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(server.Client()),
		WithTelegramBaseURL(server.URL),
		WithNow(func() time.Time { return testNow }),
	)
	d.Notify(context.Background(), installedEvent())

	if path != "/botsecret-token/sendMessage" {
		t.Fatalf("path = %q", path)
	}
	if body["chat_id"] != "12345" {
		t.Fatalf("chat_id = %v", body["chat_id"])
	}
	text, _ := body["text"].(string)
	if !strings.Contains(text, "DockUp updated 1 container") || !strings.Contains(text, "- nginx: success") {
		t.Fatalf("text = %s", text)
	}
	if body["disable_web_page_preview"] != true {
		t.Fatalf("disable_web_page_preview = %v", body["disable_web_page_preview"])
	}

	status := d.Status()[ChannelTelegram]
	if !status.OK || status.Error != "" || !status.LastAttempt.Equal(testNow) {
		t.Fatalf("status = %+v", status)
	}
}

func TestTelegramErrorsDoNotLeakToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized secret-token"}`))
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Telegram = model.TelegramChannel{Enabled: true, Token: "secret-token", ChatID: "1"}

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(server.Client()),
		WithTelegramBaseURL(server.URL),
	)
	d.Notify(context.Background(), installedEvent())

	status := d.Status()[ChannelTelegram]
	if status.OK {
		t.Fatal("status should be failed")
	}
	if !strings.Contains(status.Error, "401") {
		t.Fatalf("error = %q", status.Error)
	}
	if strings.Contains(status.Error, "secret-token") {
		t.Fatalf("error leaks token: %q", status.Error)
	}
}

func TestTelegramNetworkErrorDoesNotLeakToken(t *testing.T) {
	settings := model.DefaultSettings()
	settings.Notifications.Telegram = model.TelegramChannel{Enabled: true, Token: "secret-token", ChatID: "1"}

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(&http.Client{Timeout: time.Second}),
		WithTelegramBaseURL("http://127.0.0.1:1"),
	)
	d.Notify(context.Background(), installedEvent())

	status := d.Status()[ChannelTelegram]
	if status.OK {
		t.Fatal("status should be failed")
	}
	if strings.Contains(status.Error, "secret-token") {
		t.Fatalf("error leaks token: %q", status.Error)
	}
}

func TestWebhookDelivery(t *testing.T) {
	var (
		headers http.Header
		payload webhookPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	webhookURL := server.URL + "/hook?token=query-secret"
	settings.Notifications.Webhook = model.WebhookChannel{
		Enabled: true,
		URL:     webhookURL,
		Secret:  "header-secret",
	}
	settings.Notifications.Events.Failures = true

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(server.Client()),
		WithNow(func() time.Time { return testNow }),
	)
	d.Notify(context.Background(), Event{
		Type:    EventUpdateFailed,
		Trigger: model.TriggerManual,
		Summary: model.RunSummary{Checked: 2, Failed: 1, RolledBack: 1},
		Containers: []ContainerEvent{
			{Name: "api", Status: string(model.HistoryFailed), Message: "boom"},
			{Name: "db", Status: string(model.HistoryRolledBack)},
		},
		At: testNow,
	})

	if headers.Get("X-DockUp-Secret") != "header-secret" {
		t.Fatalf("secret header = %q", headers.Get("X-DockUp-Secret"))
	}
	if headers.Get("Content-Type") != "application/json" {
		t.Fatalf("content type = %q", headers.Get("Content-Type"))
	}
	if payload.Event != string(EventUpdateFailed) {
		t.Fatalf("event = %q", payload.Event)
	}
	if payload.Title != "DockUp update failed for 2 containers" {
		t.Fatalf("title = %q", payload.Title)
	}
	if !strings.Contains(payload.Message, "- api: failed (boom)") {
		t.Fatalf("message = %s", payload.Message)
	}
	if len(payload.Containers) != 2 || payload.Containers[0] != "api" || payload.Containers[1] != "db" {
		t.Fatalf("containers = %v", payload.Containers)
	}
	parsed, err := time.Parse(time.RFC3339, payload.Timestamp)
	if err != nil || !parsed.Equal(testNow) {
		t.Fatalf("timestamp = %q, err = %v", payload.Timestamp, err)
	}
	if status := d.Status()[ChannelWebhook]; !status.OK {
		t.Fatalf("status = %+v", status)
	}
}

func TestWebhookOmitsEmptySecret(t *testing.T) {
	var header string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("X-DockUp-Secret")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: server.URL}

	d := New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	d.Notify(context.Background(), installedEvent())

	if header != "" {
		t.Fatalf("secret header = %q, want empty", header)
	}
}

func TestWebhookErrorRedactsURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: server.URL + "/hook?token=query-secret"}
	d := New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	d.Notify(context.Background(), installedEvent())

	status := d.Status()[ChannelWebhook]
	if status.OK || !strings.Contains(status.Error, "500") {
		t.Fatalf("status = %+v", status)
	}
	if strings.Contains(status.Error, "query-secret") {
		t.Fatalf("error leaks URL query: %q", status.Error)
	}
}

func TestWebhookNetworkErrorRedactsURL(t *testing.T) {
	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{
		Enabled: true,
		URL:     "http://127.0.0.1:1/hook?token=query-secret",
	}
	d := New(staticSettings(settings), testLogger(), WithHTTPClient(&http.Client{Timeout: time.Second}))
	d.Notify(context.Background(), installedEvent())

	status := d.Status()[ChannelWebhook]
	if status.OK {
		t.Fatal("status should be failed")
	}
	if strings.Contains(status.Error, "query-secret") {
		t.Fatalf("error leaks URL query: %q", status.Error)
	}
}

func TestEventSelection(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: server.URL}
	settings.Notifications.Events.CheckErrors = false

	d := New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	d.Notify(context.Background(), Event{
		Type:       EventCheckError,
		Containers: []ContainerEvent{{Name: "api", Status: "check-failed"}},
		At:         testNow,
	})
	if requests != 0 {
		t.Fatalf("requests = %d, want 0", requests)
	}
	if _, ok := d.Status()[ChannelWebhook]; ok {
		t.Fatal("status should not be recorded for a filtered event")
	}

	settings.Notifications.Events.CheckErrors = true
	d = New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	d.Notify(context.Background(), Event{
		Type:       EventCheckError,
		Containers: []ContainerEvent{{Name: "api", Status: "check-failed"}},
		At:         testNow,
	})
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

func TestDisabledChannelIsSkipped(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: false, URL: server.URL}
	settings.Notifications.Telegram = model.TelegramChannel{Enabled: false, Token: "t", ChatID: "1"}
	settings.Notifications.DSM.Enabled = false

	d := New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	d.Notify(context.Background(), installedEvent())
	if requests != 0 {
		t.Fatalf("requests = %d, want 0", requests)
	}
	if len(d.Status()) != 0 {
		t.Fatalf("status = %v", d.Status())
	}
}

func TestTestBypassesEnabledToggle(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: false, URL: server.URL}

	d := New(staticSettings(settings), testLogger(), WithHTTPClient(server.Client()))
	if err := d.Test(context.Background(), ChannelWebhook); err != nil {
		t.Fatalf("test: %v", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
	if err := d.Test(context.Background(), "pager"); err == nil {
		t.Fatal("unknown channel should fail")
	}
}

func TestDSMDelivery(t *testing.T) {
	var (
		name string
		args []string
	)
	exec := func(_ context.Context, command string, commandArgs ...string) error {
		name = command
		args = append([]string(nil), commandArgs...)
		return nil
	}
	settings := model.DefaultSettings()
	settings.Notifications.DSM.Enabled = true

	d := New(staticSettings(settings), testLogger(),
		WithDSMPath("/fake/synodsmnotify"),
		WithExec(exec),
		WithNow(func() time.Time { return testNow }),
	)
	d.Notify(context.Background(), installedEvent())

	if name != "/fake/synodsmnotify" {
		t.Fatalf("command = %q", name)
	}
	wantPrefix := []string{"-c", dsmCategory, "-t", "DockUp updated 1 container", "@administrators"}
	if len(args) != len(wantPrefix)+1 {
		t.Fatalf("args = %v", args)
	}
	for i, want := range wantPrefix {
		if args[i] != want {
			t.Fatalf("args[%d] = %q, want %q", i, args[i], want)
		}
	}
	if !strings.Contains(args[len(args)-1], "- nginx: success") {
		t.Fatalf("message = %q", args[len(args)-1])
	}
	if status := d.Status()[ChannelDSM]; !status.OK {
		t.Fatalf("status = %+v", status)
	}
	if !d.DSMAvailable() {
		t.Fatal("DSM should be available")
	}
}

func TestDSMUnavailable(t *testing.T) {
	old := dsmCandidates
	dsmCandidates = nil
	t.Cleanup(func() { dsmCandidates = old })

	exec := func(context.Context, string, ...string) error {
		t.Fatal("exec must not run when synodsmnotify is missing")
		return nil
	}
	settings := model.DefaultSettings()
	settings.Notifications.DSM.Enabled = true

	d := New(staticSettings(settings), testLogger(),
		WithExec(exec),
		WithLookPath(func(string) (string, error) { return "", os.ErrNotExist }),
	)
	if d.DSMAvailable() {
		t.Fatal("DSM should not be available")
	}
	d.Notify(context.Background(), installedEvent())
	status := d.Status()[ChannelDSM]
	if status.OK || !strings.Contains(status.Error, "not available") {
		t.Fatalf("status = %+v", status)
	}
}

func TestDeliveryIsolation(t *testing.T) {
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer telegram.Close()
	webhookRequests := 0
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookRequests++
		w.WriteHeader(http.StatusOK)
	}))
	defer webhook.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Telegram = model.TelegramChannel{Enabled: true, Token: "token", ChatID: "1"}
	settings.Notifications.Webhook = model.WebhookChannel{Enabled: true, URL: webhook.URL}

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(webhook.Client()),
		WithTelegramBaseURL(telegram.URL),
	)
	d.Notify(context.Background(), installedEvent())

	statuses := d.Status()
	if statuses[ChannelTelegram].OK {
		t.Fatal("telegram should fail")
	}
	if !statuses[ChannelWebhook].OK {
		t.Fatalf("webhook should succeed: %+v", statuses[ChannelWebhook])
	}
	if webhookRequests != 1 {
		t.Fatalf("webhook requests = %d", webhookRequests)
	}
}

func TestWebhookDoesNotFollowCrossHostRedirect(t *testing.T) {
	var leaked string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-DockUp-Secret")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	settings := model.DefaultSettings()
	settings.Notifications.Webhook = model.WebhookChannel{
		Enabled: true,
		URL:     redirector.URL,
		Secret:  "header-secret",
	}
	settings.Notifications.Events.Installed = true

	d := New(staticSettings(settings), testLogger(),
		WithHTTPClient(&http.Client{Timeout: time.Second}),
		WithNow(func() time.Time { return testNow }),
	)
	d.Notify(context.Background(), installedEvent())

	if leaked != "" {
		t.Fatalf("webhook secret reached redirect target: %q", leaked)
	}
	status := d.Status()[ChannelWebhook]
	if status.OK {
		t.Fatal("redirected webhook should fail")
	}
	if strings.Contains(status.Error, "header-secret") {
		t.Fatalf("status leaks secret: %q", status.Error)
	}
}
