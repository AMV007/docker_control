package docker

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/container"
)

type stateReader func(context.Context) (*container.State, error)

func waitForHealth(ctx context.Context, inspect stateReader, timeout, settle, poll time.Duration) error {
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	if settle <= 0 {
		settle = 30 * time.Second
	}
	if poll <= 0 {
		poll = time.Second
	}

	start := time.Now()
	deadline := start.Add(timeout)

	for {
		state, err := inspect(ctx)
		if err != nil {
			return fmt.Errorf("read container state: %w", err)
		}
		if state == nil {
			return fmt.Errorf("container state is unavailable")
		}

		hasHealthcheck := state.Health != nil &&
			state.Health.Status != "" &&
			state.Health.Status != container.NoHealthcheck

		if hasHealthcheck {
			switch state.Health.Status {
			case container.Healthy:
				return nil
			case container.Unhealthy:
				return fmt.Errorf("container is unhealthy")
			}
		}

		if state.Restarting {
			return fmt.Errorf("container is restarting")
		}

		if !state.Running {
			if state.Status == container.StateCreated && time.Since(start) < 5*time.Second {
				// A freshly started container may still report "created".
			} else if state.Error != "" {
				return fmt.Errorf("container exited with code %d: %s", state.ExitCode, state.Error)
			} else {
				return fmt.Errorf("container exited with code %d", state.ExitCode)
			}
		}

		if !hasHealthcheck && time.Since(start) >= settle {
			return nil
		}

		if !time.Now().Before(deadline) {
			if hasHealthcheck {
				return fmt.Errorf("health check timed out after %s (last status %q)", timeout, state.Health.Status)
			}
			return fmt.Errorf("container did not stay running for %s", settle)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(poll):
		}
	}
}
