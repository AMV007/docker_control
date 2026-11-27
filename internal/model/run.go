package model

import "time"

// RunKind is the type of a run.
type RunKind string

const (
	RunCheck       RunKind = "check"
	RunUpdate      RunKind = "update"
	RunCheckUpdate RunKind = "check-update"
)

// RunState is the lifecycle state of a run.
type RunState string

const (
	RunRunning  RunState = "running"
	RunFinished RunState = "finished"
	RunFailed   RunState = "failed"
)

// Scheduler run results.
const (
	RunResultSuccess             = "success"
	RunResultCompletedWithErrors = "completed-with-errors"
	RunResultFailed              = "failed"
)

// RunStep is one progress event inside a run.
type RunStep struct {
	Time      time.Time `json:"time"`
	Container string    `json:"container,omitempty"`
	Step      string    `json:"step"`
	Status    string    `json:"status"`
	Message   string    `json:"message,omitempty"`
}

// RunSummary aggregates a finished run.
type RunSummary struct {
	Checked    int `json:"checked"`
	Updated    int `json:"updated"`
	UpToDate   int `json:"upToDate"`
	Outdated   int `json:"outdated,omitempty"`
	RolledBack int `json:"rolledBack"`
	Failed     int `json:"failed"`
	Skipped    int `json:"skipped"`
}

// Run is a check or update execution.
type Run struct {
	ID         string     `json:"id"`
	Kind       RunKind    `json:"kind"`
	Trigger    Trigger    `json:"trigger"`
	State      RunState   `json:"state"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Steps      []RunStep  `json:"steps"`
	Summary    RunSummary `json:"summary"`
	Error      string     `json:"error,omitempty"`
}

// SchedulerState is persisted between service restarts.
type SchedulerState struct {
	LastRunAt   *time.Time  `json:"lastRunAt,omitempty"`
	NextRunAt   *time.Time  `json:"nextRunAt,omitempty"`
	LastSummary *RunSummary `json:"lastSummary,omitempty"`
	LastResult  string      `json:"lastResult,omitempty"`
}

// LastRun is the most recent completed run, regardless of trigger.
type LastRun struct {
	At       time.Time  `json:"at"`
	Kind     RunKind    `json:"kind"`
	Trigger  Trigger    `json:"trigger"`
	Result   string     `json:"result"`
	Summary  RunSummary `json:"summary"`
	Problems []string   `json:"problems,omitempty"`
}

// RunResultFor maps a finished run to its persisted result label.
func RunResultFor(summary RunSummary, err error) string {
	switch {
	case err != nil:
		return RunResultFailed
	case summary.Failed > 0 || summary.RolledBack > 0:
		return RunResultCompletedWithErrors
	default:
		return RunResultSuccess
	}
}
