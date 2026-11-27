package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/store"
)

const demoSeedKey = "demo_seeded"

func seedDemoStore(ctx context.Context, db *store.Store, engine docker.Engine, logger *slog.Logger) error {
	raw, ok, err := db.Meta(demoSeedKey)
	if err != nil {
		return fmt.Errorf("read demo seed marker: %w", err)
	}
	if ok && string(raw) == "1" {
		return nil
	}

	now := time.Now().UTC()
	settings := model.DefaultSettings()
	settings.Schedule.Enabled = true
	settings.Schedule.Mode = model.ScheduleDaily
	settings.Schedule.DailyAt = "03:00"
	settings.Schedule.WindowEnabled = true
	settings.Schedule.WindowStart = "03:00"
	settings.Schedule.WindowEnd = "05:00"
	settings.Health.TimeoutSeconds = 120
	settings.Health.SettleSeconds = 15
	settings.Notifications.Events.CheckErrors = true
	if err := db.SaveSettings(settings); err != nil {
		return fmt.Errorf("save demo settings: %w", err)
	}

	for _, name := range []string{"storefront-web", "storefront-api", "worker"} {
		policy := model.Policy{
			AutoUpdate: true,
			Source:     model.PolicySourceUI,
			UpdatedAt:  now.Add(-time.Hour),
		}
		if err := db.SavePolicy(name, policy); err != nil {
			return fmt.Errorf("save demo policy for %s: %w", name, err)
		}
	}

	containers, err := engine.List(ctx)
	if err != nil {
		return fmt.Errorf("list demo containers: %w", err)
	}
	for _, container := range containers {
		check := fake.DemoCheck(ctx, container.Image, container.RepoDigests, nil)
		if err := db.SaveCheck(container.Name, check); err != nil {
			return fmt.Errorf("save demo check for %s: %w", container.Name, err)
		}
	}

	lastRun := model.LastRun{
		At:      now.Add(-3 * time.Hour),
		Kind:    model.RunCheck,
		Trigger: model.TriggerSchedule,
		Result:  model.RunResultSuccess,
		Summary: model.RunSummary{Checked: 3, UpToDate: 1, Outdated: 2},
	}
	if err := db.SaveLastRun(lastRun); err != nil {
		return fmt.Errorf("save demo last run: %w", err)
	}
	scheduleState := model.SchedulerState{LastRunAt: &now}
	if err := db.SaveSchedulerState(scheduleState); err != nil {
		return fmt.Errorf("save demo scheduler state: %w", err)
	}

	if err := db.SetMeta(demoSeedKey, []byte("1")); err != nil {
		return fmt.Errorf("save demo seed marker: %w", err)
	}
	logger.Info("demo data seeded", "containers", len(containers), "policies", 3)
	return nil
}
