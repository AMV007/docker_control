package policy

import (
	"strings"

	"github.com/maxim/dockup/internal/model"
)

// Resolve returns the effective auto-update decision for a container.
func Resolve(container model.Container, policies map[string]model.Policy) (bool, string) {
	if stored, ok := policies[container.Name]; ok {
		if container.UnsafeReason != "" {
			return false, stored.Source
		}
		return stored.AutoUpdate, stored.Source
	}
	value, labeled := container.Labels[model.LabelAutoUpdate]
	if !labeled {
		return false, model.PolicySourceDefault
	}
	if container.UnsafeReason != "" {
		return false, model.PolicySourceLabel
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true, model.PolicySourceLabel
	default:
		return false, model.PolicySourceLabel
	}
}

// Apply stores the effective decision on the container.
func Apply(container *model.Container, policies map[string]model.Policy) {
	container.AutoUpdate, container.PolicySource = Resolve(*container, policies)
}
