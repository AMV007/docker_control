package store

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/model"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data", "dockup.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestSettingsDefaultsAndRoundTrip(t *testing.T) {
	s, path := openTemp(t)

	settings, err := s.Settings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if !reflect.DeepEqual(settings, model.DefaultSettings()) {
		t.Fatalf("defaults mismatch: %+v", settings)
	}

	settings.Schedule.Enabled = true
	settings.Schedule.Mode = model.ScheduleDaily
	settings.Schedule.DailyAt = "04:30"
	settings.Notifications.Telegram.Enabled = true
	settings.Notifications.Telegram.Token = "token"
	settings.Notifications.Telegram.ChatID = "42"
	settings.Registries = []model.RegistryCredential{{Host: "ghcr.io", Username: "u", Password: "p"}}

	if err := s.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()

	got, err := reopened.Settings()
	if err != nil {
		t.Fatalf("settings after reopen: %v", err)
	}
	if !reflect.DeepEqual(got, settings) {
		t.Fatalf("settings mismatch: got %+v want %+v", got, settings)
	}
}

func TestSaveSettingsRejectsInvalid(t *testing.T) {
	s, _ := openTemp(t)

	settings := model.DefaultSettings()
	settings.Schedule.Mode = "weekly"

	err := s.SaveSettings(settings)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if _, ok := err.(model.FieldErrors); !ok {
		t.Fatalf("expected FieldErrors, got %T", err)
	}

	got, err := s.Settings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if got.Schedule.Mode != model.ScheduleInterval {
		t.Fatal("invalid settings were persisted")
	}
}

func TestPolicyCRUD(t *testing.T) {
	s, path := openTemp(t)

	if _, found, err := s.Policy("web"); err != nil || found {
		t.Fatalf("unexpected policy: found=%v err=%v", found, err)
	}

	policy := model.Policy{AutoUpdate: true, Source: model.PolicySourceUI, UpdatedAt: time.Now().UTC().Truncate(time.Second)}
	if err := s.SavePolicy("web", policy); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	got, found, err := s.Policy("web")
	if err != nil || !found {
		t.Fatalf("policy: found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(got, policy) {
		t.Fatalf("policy = %+v", got)
	}

	all, err := s.Policies()
	if err != nil || len(all) != 1 || !all["web"].AutoUpdate {
		t.Fatalf("policies = %+v err=%v", all, err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()

	if got, found, err := reopened.Policy("web"); err != nil || !found || !got.AutoUpdate {
		t.Fatalf("policy after reopen: found=%v err=%v got=%+v", found, err, got)
	}

	if err := reopened.DeletePolicy("web"); err != nil {
		t.Fatalf("delete policy: %v", err)
	}
	if _, found, err := reopened.Policy("web"); err != nil || found {
		t.Fatalf("policy not deleted: found=%v err=%v", found, err)
	}
}

func TestCheckCache(t *testing.T) {
	s, _ := openTemp(t)

	result := model.CheckResult{
		Status:       model.UpdateAvailable,
		RemoteDigest: "sha256:abc",
		CheckedAt:    time.Now().UTC().Truncate(time.Second),
	}
	if err := s.SaveCheck("web", result); err != nil {
		t.Fatalf("save check: %v", err)
	}

	got, found, err := s.Check("web")
	if err != nil || !found {
		t.Fatalf("check: found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(got, result) {
		t.Fatalf("check = %+v", got)
	}

	all, err := s.Checks()
	if err != nil || len(all) != 1 {
		t.Fatalf("checks = %+v err=%v", all, err)
	}

	if err := s.DeleteCheck("web"); err != nil {
		t.Fatalf("delete check: %v", err)
	}
	if _, found, err := s.Check("web"); err != nil || found {
		t.Fatalf("check not deleted: found=%v err=%v", found, err)
	}
}

func TestLastRunRoundTrip(t *testing.T) {
	s, path := openTemp(t)
	at := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	want := model.LastRun{
		At:       at,
		Kind:     model.RunCheckUpdate,
		Trigger:  model.TriggerSchedule,
		Result:   model.RunResultCompletedWithErrors,
		Summary:  model.RunSummary{Checked: 2, Failed: 1},
		Problems: []string{"web"},
	}
	if err := s.SaveLastRun(want); err != nil {
		t.Fatalf("save last run: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	got, err := reopened.LastRun()
	if err != nil || got == nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("last run = %+v, %v", got, err)
	}
}

func TestMeta(t *testing.T) {
	s, path := openTemp(t)

	if err := s.SetMeta("custom", []byte("value")); err != nil {
		t.Fatalf("set meta: %v", err)
	}
	value, found, err := s.Meta("custom")
	if err != nil || !found || string(value) != "value" {
		t.Fatalf("meta = %q found=%v err=%v", value, found, err)
	}
	if err := s.DeleteMeta("custom"); err != nil {
		t.Fatalf("delete meta: %v", err)
	}
	if _, found, err := s.Meta("custom"); err != nil || found {
		t.Fatalf("meta not deleted: found=%v err=%v", found, err)
	}

	version, err := s.SchemaVersion()
	if err != nil || version != "1" {
		t.Fatalf("schema = %q err=%v", version, err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	if version, err := reopened.SchemaVersion(); err != nil || version != "1" {
		t.Fatalf("schema after reopen = %q err=%v", version, err)
	}
}

func TestHistoryPaginationFilterAndRetention(t *testing.T) {
	s, _ := openTemp(t)
	base := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)

	for i := 1; i <= model.DefaultHistoryLimit+5; i++ {
		container := "web"
		if i%2 == 1 {
			container = "db"
		}
		entry := model.HistoryEntry{
			Container:  container,
			Image:      "example/app:latest",
			Status:     model.HistorySuccess,
			Trigger:    model.TriggerSchedule,
			StartedAt:  base.Add(time.Duration(i) * time.Minute),
			FinishedAt: base.Add(time.Duration(i)*time.Minute + time.Second),
			DurationMS: 1000,
		}
		got, err := s.AddHistory(entry)
		if err != nil {
			t.Fatalf("add history %d: %v", i, err)
		}
		if got.ID != uint64(i) {
			t.Fatalf("id = %d, want %d", got.ID, i)
		}
	}

	entries, total, err := s.History(model.HistoryFilter{})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if total != model.DefaultHistoryLimit {
		t.Fatalf("total = %d", total)
	}
	if len(entries) != 50 {
		t.Fatalf("page len = %d", len(entries))
	}
	if entries[0].ID != uint64(model.DefaultHistoryLimit+5) {
		t.Fatalf("newest id = %d", entries[0].ID)
	}
	for _, entry := range entries {
		if entry.ID <= 5 {
			t.Fatalf("old entry %d was not pruned", entry.ID)
		}
	}

	web, webTotal, err := s.History(model.HistoryFilter{Container: "web", Limit: 10, Offset: 10})
	if err != nil {
		t.Fatalf("filtered history: %v", err)
	}
	if webTotal != 500 {
		t.Fatalf("web total = %d", webTotal)
	}
	if len(web) != 10 {
		t.Fatalf("web page len = %d", len(web))
	}
	for _, entry := range web {
		if entry.Container != "web" {
			t.Fatalf("unexpected container %q", entry.Container)
		}
	}
	if web[0].ID <= web[1].ID {
		t.Fatal("history is not newest-first")
	}

	recent, err := s.HistoryFor("db", 3)
	if err != nil {
		t.Fatalf("history for: %v", err)
	}
	if len(recent) != 3 {
		t.Fatalf("recent len = %d", len(recent))
	}
	for _, entry := range recent {
		if entry.Container != "db" {
			t.Fatalf("unexpected container %q", entry.Container)
		}
	}

	if entry, found, err := s.HistoryEntry(uint64(model.DefaultHistoryLimit + 5)); err != nil || !found || entry.Container == "" {
		t.Fatalf("entry: found=%v err=%v entry=%+v", found, err, entry)
	}
	if _, found, err := s.HistoryEntry(1); err != nil || found {
		t.Fatalf("pruned entry found=%v err=%v", found, err)
	}

	statusTotal := 0
	_, statusTotal, err = s.History(model.HistoryFilter{Status: string(model.HistorySuccess), Limit: 1})
	if err != nil || statusTotal != model.DefaultHistoryLimit {
		t.Fatalf("status total = %d err=%v", statusTotal, err)
	}
}

func TestDatabasePermissions(t *testing.T) {
	_, path := openTemp(t)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("db mode = %o", mode)
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if mode := dirInfo.Mode().Perm(); mode != 0o700 {
		t.Fatalf("dir mode = %o", mode)
	}
}

func TestHistoryRequiresContainer(t *testing.T) {
	s, _ := openTemp(t)
	if _, err := s.AddHistory(model.HistoryEntry{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestHistoryRetentionWithExistingEntries(t *testing.T) {
	s, _ := openTemp(t)
	for i := 0; i < 10; i++ {
		if _, err := s.AddHistory(model.HistoryEntry{Container: fmt.Sprintf("c%d", i)}); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	entries, total, err := s.History(model.HistoryFilter{Limit: 5})
	if err != nil || total != 10 || len(entries) != 5 {
		t.Fatalf("entries=%d total=%d err=%v", len(entries), total, err)
	}
	if entries[0].Container != "c9" {
		t.Fatalf("newest = %q", entries[0].Container)
	}
}
