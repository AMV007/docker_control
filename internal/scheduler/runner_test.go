package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(t.TempDir() + "/dockup.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func saveSchedule(t *testing.T, s *store.Store, schedule model.ScheduleSettings) {
	t.Helper()
	settings := model.DefaultSettings()
	settings.Schedule = schedule
	if err := s.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
}

func TestRunnerRunsDueSchedule(t *testing.T) {
	s := newTestStore(t)
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{
		Enabled:       true,
		Mode:          model.ScheduleDaily,
		DailyAt:       "03:00",
		WindowEnabled: false,
	})

	var (
		calls   int
		trigger model.Trigger
	)
	r := New(s, func(_ context.Context, tr model.Trigger) (model.RunSummary, error) {
		calls++
		trigger = tr
		return model.RunSummary{Checked: 2, UpToDate: 2}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if calls != 1 {
		t.Fatalf("run calls = %d, want 1", calls)
	}
	if trigger != model.TriggerSchedule {
		t.Fatalf("trigger = %q, want schedule", trigger)
	}

	state, err := s.SchedulerState()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if state.LastRunAt == nil || !state.LastRunAt.Equal(now) {
		t.Fatalf("last run = %v, want %v", state.LastRunAt, now)
	}
	wantNext := time.Date(2026, 11, 28, 3, 0, 0, 0, loc)
	if state.NextRunAt == nil || !state.NextRunAt.Equal(wantNext) {
		t.Fatalf("next run = %v, want %v", state.NextRunAt, wantNext)
	}
	if state.LastResult != model.RunResultSuccess {
		t.Fatalf("last result = %q, want success", state.LastResult)
	}
	if state.LastSummary == nil || state.LastSummary.Checked != 2 {
		t.Fatalf("last summary = %+v", state.LastSummary)
	}

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if calls != 1 {
		t.Fatalf("second tick ran again: calls = %d", calls)
	}
}

func TestRunnerDisabledClearsNextRun(t *testing.T) {
	s := newTestStore(t)
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 1, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{Enabled: true, Mode: model.ScheduleDaily, DailyAt: "03:00"})

	r := New(s, func(context.Context, model.Trigger) (model.RunSummary, error) {
		t.Fatal("run must not be called when disabled")
		return model.RunSummary{}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	state, _ := s.SchedulerState()
	if state.NextRunAt == nil {
		t.Fatal("next run should be set for enabled schedule")
	}

	saveSchedule(t, s, model.ScheduleSettings{Enabled: false, Mode: model.ScheduleDaily, DailyAt: "03:00"})
	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("disabled tick: %v", err)
	}
	state, _ = s.SchedulerState()
	if state.NextRunAt != nil {
		t.Fatalf("next run = %v, want nil", state.NextRunAt)
	}
}

func TestRunnerDefersToWindow(t *testing.T) {
	s := newTestStore(t)
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 1, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{
		Enabled:       true,
		Mode:          model.ScheduleDaily,
		DailyAt:       "02:00",
		WindowEnabled: true,
		WindowStart:   "03:00",
		WindowEnd:     "05:00",
	})

	r := New(s, func(context.Context, model.Trigger) (model.RunSummary, error) {
		t.Fatal("run must not be called outside the window")
		return model.RunSummary{}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	state, _ := s.SchedulerState()
	want := time.Date(2026, 11, 27, 3, 0, 0, 0, loc)
	if state.NextRunAt == nil || !state.NextRunAt.Equal(want) {
		t.Fatalf("next run = %v, want %v", state.NextRunAt, want)
	}
}

func TestRunnerReportsFailures(t *testing.T) {
	s := newTestStore(t)
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{Enabled: true, Mode: model.ScheduleDaily, DailyAt: "03:00"})

	runErr := errors.New("engine unavailable")
	r := New(s, func(context.Context, model.Trigger) (model.RunSummary, error) {
		return model.RunSummary{}, runErr
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }

	if err := r.Tick(context.Background()); !errors.Is(err, runErr) {
		t.Fatalf("tick error = %v, want %v", err, runErr)
	}
	state, _ := s.SchedulerState()
	if state.LastResult != model.RunResultFailed {
		t.Fatalf("last result = %q, want failed", state.LastResult)
	}
	if state.LastRunAt == nil {
		t.Fatal("last run time should be set after a failed run")
	}
}

func TestRunnerMarksPartialFailures(t *testing.T) {
	s := newTestStore(t)
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{Enabled: true, Mode: model.ScheduleDaily, DailyAt: "03:00"})

	r := New(s, func(context.Context, model.Trigger) (model.RunSummary, error) {
		return model.RunSummary{Checked: 3, Updated: 1, RolledBack: 1, Failed: 1}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	state, _ := s.SchedulerState()
	if state.LastResult != model.RunResultCompletedWithErrors {
		t.Fatalf("last result = %q, want %q", state.LastResult, model.RunResultCompletedWithErrors)
	}
}

func TestRunnerPersistsStateAcrossRestart(t *testing.T) {
	path := t.TempDir() + "/dockup.db"
	s, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	loc := time.FixedZone("TEST", 3*3600)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, loc)
	saveSchedule(t, s, model.ScheduleSettings{Enabled: true, Mode: model.ScheduleDaily, DailyAt: "03:00"})

	r := New(s, func(context.Context, model.Trigger) (model.RunSummary, error) {
		return model.RunSummary{Checked: 1}, nil
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.now = func() time.Time { return now }
	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	s2, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer s2.Close()

	state, err := s2.SchedulerState()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if state.LastRunAt == nil || !state.LastRunAt.Equal(now) {
		t.Fatalf("last run = %v, want %v", state.LastRunAt, now)
	}
	wantNext := time.Date(2026, 11, 28, 3, 0, 0, 0, loc)
	if state.NextRunAt == nil || !state.NextRunAt.Equal(wantNext) {
		t.Fatalf("next run = %v, want %v", state.NextRunAt, wantNext)
	}
}
