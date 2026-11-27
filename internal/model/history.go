package model

import "time"

// HistoryStatus is the outcome of one update attempt.
type HistoryStatus string

const (
	HistorySuccess    HistoryStatus = "success"
	HistoryRolledBack HistoryStatus = "rolled_back"
	HistoryFailed     HistoryStatus = "failed"
	HistorySkipped    HistoryStatus = "skipped"
)

// Trigger identifies what started an update.
type Trigger string

const (
	TriggerManual    Trigger = "manual"
	TriggerSchedule  Trigger = "schedule"
	TriggerUpdateAll Trigger = "update-all"
	TriggerRunNow    Trigger = "run-now"
)

// HistoryEntry is one update attempt.
type HistoryEntry struct {
	ID          uint64        `json:"id"`
	Container   string        `json:"container"`
	Project     string        `json:"project,omitempty"`
	Image       string        `json:"image"`
	FromDigest  string        `json:"fromDigest,omitempty"`
	ToDigest    string        `json:"toDigest,omitempty"`
	FromImageID string        `json:"fromImageId,omitempty"`
	ToImageID   string        `json:"toImageId,omitempty"`
	Status      HistoryStatus `json:"status"`
	Trigger     Trigger       `json:"trigger"`
	StartedAt   time.Time     `json:"startedAt"`
	FinishedAt  time.Time     `json:"finishedAt"`
	DurationMS  int64         `json:"durationMs"`
	Message     string        `json:"message,omitempty"`
	RunID       string        `json:"runId,omitempty"`
}

// HistoryFilter selects history entries.
type HistoryFilter struct {
	Container string
	Status    string
	Limit     int
	Offset    int
}
