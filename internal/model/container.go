package model

import "time"

// Container is the dashboard representation of a Docker container.
type Container struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Image        string      `json:"image"`
	Tag          string      `json:"tag"`
	ImageID      string      `json:"imageId"`
	RepoDigests  []string    `json:"repoDigests,omitempty"`
	State        string      `json:"state"`
	Health       string      `json:"health"`
	Project      string      `json:"project,omitempty"`
	Service      string      `json:"service,omitempty"`
	Created      time.Time   `json:"created"`
	AutoUpdate   bool        `json:"autoUpdate"`
	PolicySource string      `json:"policySource,omitempty"`
	UnsafeReason string      `json:"unsafeReason,omitempty"`
	Check        CheckResult `json:"check"`
}

// UpdateStatus is the result of the last registry check.
type UpdateStatus string

const (
	UpdateUnknown     UpdateStatus = "unknown"
	UpdateUpToDate    UpdateStatus = "up-to-date"
	UpdateAvailable   UpdateStatus = "available"
	UpdateCheckFailed UpdateStatus = "check-failed"
	UpdatePinned      UpdateStatus = "pinned"
	UpdateLocal       UpdateStatus = "local"
)

// CheckResult describes whether a newer image exists in the registry.
type CheckResult struct {
	Status       UpdateStatus `json:"status"`
	RemoteDigest string       `json:"remoteDigest,omitempty"`
	CheckedAt    time.Time    `json:"checkedAt,omitempty"`
	Error        string       `json:"error,omitempty"`
}

// Policy is a per-container auto-update decision.
type Policy struct {
	AutoUpdate bool      `json:"autoUpdate"`
	Source     string    `json:"source"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Policy sources.
const (
	PolicySourceUI      = "ui"
	PolicySourceLabel   = "label"
	PolicySourceDefault = "default"
)
