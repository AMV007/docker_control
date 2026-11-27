package docker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
)

func runningState() *container.State {
	return &container.State{Status: container.StateRunning, Running: true}
}

func healthState(status string) *container.State {
	return &container.State{
		Status:  container.StateRunning,
		Running: true,
		Health:  &container.Health{Status: status},
	}
}

func scriptedReader(states ...*container.State) stateReader {
	index := 0
	return func(context.Context) (*container.State, error) {
		if index >= len(states) {
			return states[len(states)-1], nil
		}
		state := states[index]
		index++
		return state, nil
	}
}

func TestWaitForHealthHealthy(t *testing.T) {
	err := waitForHealth(context.Background(), scriptedReader(healthState(container.Healthy)), time.Second, time.Millisecond, time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWaitForHealthStartingThenHealthy(t *testing.T) {
	reader := scriptedReader(healthState(container.Starting), healthState(container.Healthy))
	err := waitForHealth(context.Background(), reader, time.Second, time.Millisecond, time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWaitForHealthUnhealthy(t *testing.T) {
	err := waitForHealth(context.Background(), scriptedReader(healthState(container.Unhealthy)), time.Second, time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "unhealthy") {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthExited(t *testing.T) {
	exited := &container.State{Status: container.StateExited, ExitCode: 3}
	err := waitForHealth(context.Background(), scriptedReader(exited), time.Second, time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "exited with code 3") {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthRestarting(t *testing.T) {
	restarting := &container.State{Status: container.StateRestarting, Running: true, Restarting: true}
	err := waitForHealth(context.Background(), scriptedReader(restarting), time.Second, time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "restarting") {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthNoHealthcheckSettles(t *testing.T) {
	err := waitForHealth(context.Background(), scriptedReader(runningState()), 200*time.Millisecond, 10*time.Millisecond, time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWaitForHealthNoHealthcheckExitsDuringSettle(t *testing.T) {
	exited := &container.State{Status: container.StateExited, ExitCode: 1}
	reader := scriptedReader(runningState(), exited)
	err := waitForHealth(context.Background(), reader, 200*time.Millisecond, 50*time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "exited with code 1") {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthTimeout(t *testing.T) {
	reader := scriptedReader(healthState(container.Starting))
	err := waitForHealth(context.Background(), reader, 20*time.Millisecond, time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := waitForHealth(ctx, scriptedReader(runningState()), time.Second, time.Second, time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestWaitForHealthInspectError(t *testing.T) {
	reader := func(context.Context) (*container.State, error) {
		return nil, errors.New("socket closed")
	}
	err := waitForHealth(context.Background(), reader, time.Second, time.Millisecond, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "socket closed") {
		t.Fatalf("error = %v", err)
	}
}
