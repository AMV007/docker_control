package model

import "time"

// Container is the dashboard representation of a Docker container.
type Container struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	Tag           string            `json:"tag"`
	ImageID       string            `json:"imageId"`
	RepoDigests   []string          `json:"repoDigests,omitempty"`
	State         string            `json:"state"`
	Health        string            `json:"health"`
	Project       string            `json:"project,omitempty"`
	Service       string            `json:"service,omitempty"`
	RestartPolicy string            `json:"restartPolicy,omitempty"`
	Created       time.Time         `json:"created"`
	LastUpdateAt  *time.Time        `json:"lastUpdateAt,omitempty"`
	Networks      []string          `json:"networks,omitempty"`
	Ports         []Port            `json:"ports,omitempty"`
	Mounts        []Mount           `json:"mounts,omitempty"`
	AutoUpdate    bool              `json:"autoUpdate"`
	PolicySource  string            `json:"policySource,omitempty"`
	UnsafeReason  string            `json:"unsafeReason,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
	Check         CheckResult       `json:"check"`
	Problem       bool              `json:"problem"`
}

// Port is a container port mapping.
type Port struct {
	ContainerPort uint16 `json:"containerPort"`
	HostPort      uint16 `json:"hostPort,omitempty"`
	HostIP        string `json:"hostIp,omitempty"`
	Protocol      string `json:"protocol"`
}

// Mount is a container volume or bind mount.
type Mount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"readOnly"`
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

// LabelAutoUpdate is the optional Docker label that enables auto-updates.
const LabelAutoUpdate = "dockup.enable"

// Policy sources.
const (
	PolicySourceUI      = "ui"
	PolicySourceLabel   = "label"
	PolicySourceDefault = "default"
)
