package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/model"
)

func TestFormat(t *testing.T) {
	at := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	summary := model.RunSummary{Checked: 5, Updated: 2, UpToDate: 3}

	installed := Format(Event{
		Type:    EventUpdateInstalled,
		Trigger: model.TriggerSchedule,
		Summary: summary,
		Containers: []ContainerEvent{
			{Name: "nginx", Status: string(model.HistorySuccess)},
			{Name: "redis", Status: string(model.HistorySuccess)},
		},
		At: at,
	})
	if installed.Title != "DockUp updated 2 containers" {
		t.Fatalf("title = %q", installed.Title)
	}
	for _, want := range []string{
		"scheduled",
		"- nginx: success",
		"- redis: success",
		"Checked 5, updated 2, up to date 3",
		"2026-11-27 08:00:00 UTC",
	} {
		if !strings.Contains(installed.Body, want) {
			t.Fatalf("body missing %q:\n%s", want, installed.Body)
		}
	}
	if len(installed.Containers) != 2 || installed.Containers[0] != "nginx" {
		t.Fatalf("containers = %v", installed.Containers)
	}

	failed := Format(Event{
		Type:    EventUpdateFailed,
		Trigger: model.TriggerManual,
		Summary: model.RunSummary{Checked: 1, RolledBack: 1},
		Containers: []ContainerEvent{
			{Name: "api", Status: string(model.HistoryRolledBack), Message: "health check failed"},
		},
		At: at,
	})
	if failed.Title != "DockUp update failed for 1 container" {
		t.Fatalf("title = %q", failed.Title)
	}
	if !strings.Contains(failed.Body, "- api: rolled_back (health check failed)") {
		t.Fatalf("body = %s", failed.Body)
	}

	check := Format(Event{
		Type:       EventCheckError,
		Summary:    model.RunSummary{Checked: 1},
		Containers: []ContainerEvent{{Name: "api", Status: "check-failed", Message: "401 unauthorized"}},
		At:         at,
	})
	if check.Title != "DockUp check failed for 1 container" {
		t.Fatalf("title = %q", check.Title)
	}
	if !strings.Contains(check.Body, "- api: check-failed (401 unauthorized)") {
		t.Fatalf("body = %s", check.Body)
	}

	test := Format(Event{Type: EventTest, At: at})
	if test.Title != "DockUp test notification" {
		t.Fatalf("title = %q", test.Title)
	}
	if !strings.Contains(test.Body, "test notification") {
		t.Fatalf("body = %s", test.Body)
	}
}
