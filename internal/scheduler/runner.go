package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/maxim/dockup/internal/model"
)

// Store is the slice of the persistence layer the scheduler needs.
type Store interface {
	Settings() (model.Settings, error)
	SchedulerState() (model.SchedulerState, error)
	SaveSchedulerState(model.SchedulerState) error
}

// RunFunc executes one automatic run.
type RunFunc func(ctx context.Context, trigger model.Trigger) (model.RunSummary, error)

// Runner triggers scheduled runs and persists the next due time.
type Runner struct {
	store    Store
	run      RunFunc
	log      *slog.Logger
	now      func() time.Time
	interval time.Duration
}

// New creates a scheduler runner.
func New(store Store, run RunFunc, logger *slog.Logger) *Runner {
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{
		store:    store,
		run:      run,
		log:      logger,
		now:      time.Now,
		interval: 30 * time.Second,
	}
}

// Run blocks until ctx is canceled, checking the schedule every interval.
func (r *Runner) Run(ctx context.Context) error {
	r.tick(ctx)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}

func (r *Runner) tick(ctx context.Context) {
	if err := r.Tick(ctx); err != nil && ctx.Err() == nil {
		r.log.Error("scheduler tick failed", "error", err)
	}
}

// Tick evaluates the schedule once. It is exported so tests can drive the
// scheduler without waiting for the ticker.
func (r *Runner) Tick(ctx context.Context) error {
	settings, err := r.store.Settings()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	state, err := r.store.SchedulerState()
	if err != nil {
		return fmt.Errorf("load scheduler state: %w", err)
	}
	original, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode scheduler state: %w", err)
	}

	now := r.now()
	if !settings.Schedule.Enabled {
		state.NextRunAt = nil
		return r.persist(original, state)
	}

	var lastRun time.Time
	if state.LastRunAt != nil {
		lastRun = *state.LastRunAt
	}
	next, ok := NextRun(now, settings.Schedule, lastRun)
	if !ok {
		state.NextRunAt = nil
		return r.persist(original, state)
	}
	state.NextRunAt = &next
	if next.After(now) {
		return r.persist(original, state)
	}

	summary, runErr := r.run(ctx, model.TriggerSchedule)
	finished := r.now()
	state.LastRunAt = &finished
	state.LastSummary = &summary
	state.LastResult = runResult(summary, runErr)
	if next, ok := NextRun(finished, settings.Schedule, finished); ok {
		state.NextRunAt = &next
	} else {
		state.NextRunAt = nil
	}
	if err := r.persist(original, state); err != nil {
		return err
	}
	if runErr != nil {
		return fmt.Errorf("scheduled run failed: %w", runErr)
	}
	return nil
}

func (r *Runner) persist(original []byte, state model.SchedulerState) error {
	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode scheduler state: %w", err)
	}
	if bytes.Equal(original, encoded) {
		return nil
	}
	if err := r.store.SaveSchedulerState(state); err != nil {
		return fmt.Errorf("save scheduler state: %w", err)
	}
	return nil
}

func runResult(summary model.RunSummary, err error) string {
	switch {
	case err != nil:
		return model.RunResultFailed
	case summary.Failed > 0 || summary.RolledBack > 0:
		return model.RunResultCompletedWithErrors
	default:
		return model.RunResultSuccess
	}
}
