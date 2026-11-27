package model

import "time"

// UpdateJournal records the destructive phase of a container replacement so an
// interrupted update can be reconciled on the next startup.
type UpdateJournal struct {
	OriginalName string    `json:"originalName"`
	OriginalID   string    `json:"originalId"`
	BackupName   string    `json:"backupName"`
	Running      bool      `json:"running"`
	Phase        string    `json:"phase"`
	StartedAt    time.Time `json:"startedAt"`
}
