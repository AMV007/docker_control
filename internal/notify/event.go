package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/maxim/dockup/internal/model"
)

// EventType selects notification content and event filtering.
type EventType string

const (
	EventUpdateInstalled EventType = "update-installed"
	EventUpdateFailed    EventType = "update-failed"
	EventCheckError      EventType = "check-error"
	EventTest            EventType = "test"
)

// ContainerEvent describes one container in a notification.
type ContainerEvent struct {
	Name    string `json:"name"`
	Status  string `json:"status,omitempty"`
	Message string `json:"message,omitempty"`
}

// Event is the input for a notification.
type Event struct {
	Type       EventType
	Trigger    model.Trigger
	Summary    model.RunSummary
	Containers []ContainerEvent
	At         time.Time
}

// Message is a formatted, channel-neutral notification.
type Message struct {
	Event      EventType
	Title      string
	Body       string
	Containers []string
	At         time.Time
}

// Format renders an event into title and plain text.
func Format(event Event) Message {
	at := event.At
	if at.IsZero() {
		at = time.Now()
	}
	msg := Message{
		Event:      event.Type,
		At:         at,
		Containers: make([]string, 0, len(event.Containers)),
	}
	for _, container := range event.Containers {
		msg.Containers = append(msg.Containers, container.Name)
	}

	switch event.Type {
	case EventUpdateInstalled:
		count := len(event.Containers)
		if count == 0 {
			count = event.Summary.Updated
		}
		msg.Title = fmt.Sprintf("DockUp updated %d container%s", count, plural(count))
		msg.Body = fmt.Sprintf("DockUp updated %d container%s (%s).%s\n\n%s",
			count, plural(count), triggerLabel(event.Trigger), listContainers(event.Containers), summaryLine(event.Summary))
	case EventUpdateFailed:
		count := len(event.Containers)
		if count == 0 {
			count = event.Summary.Failed + event.Summary.RolledBack
		}
		msg.Title = fmt.Sprintf("DockUp update failed for %d container%s", count, plural(count))
		msg.Body = fmt.Sprintf("DockUp could not update %d container%s (%s).%s\n\n%s",
			count, plural(count), triggerLabel(event.Trigger), listContainers(event.Containers), summaryLine(event.Summary))
	case EventCheckError:
		count := len(event.Containers)
		msg.Title = fmt.Sprintf("DockUp check failed for %d container%s", count, plural(count))
		msg.Body = fmt.Sprintf("DockUp could not check %d container%s (%s).%s",
			count, plural(count), triggerLabel(event.Trigger), listContainers(event.Containers))
	case EventTest:
		msg.Title = "DockUp test notification"
		msg.Body = "This is a test notification from DockUp. If you can read this, the channel works."
	default:
		msg.Title = "DockUp notification"
		msg.Body = string(event.Type)
	}

	msg.Body = strings.TrimSpace(msg.Body) + "\n\n" + at.Format("2006-01-02 15:04:05 MST")
	return msg
}

func listContainers(containers []ContainerEvent) string {
	if len(containers) == 0 {
		return ""
	}
	var b strings.Builder
	for _, container := range containers {
		b.WriteString("\n- ")
		b.WriteString(container.Name)
		status := container.Status
		if status == "" && container.Message != "" {
			status = container.Message
			container.Message = ""
		}
		if status != "" {
			b.WriteString(": ")
			b.WriteString(status)
		}
		if container.Message != "" {
			b.WriteString(" (")
			b.WriteString(container.Message)
			b.WriteString(")")
		}
	}
	return b.String()
}

func summaryLine(summary model.RunSummary) string {
	return fmt.Sprintf("Checked %d, updated %d, up to date %d, skipped %d, rolled back %d, failed %d.",
		summary.Checked, summary.Updated, summary.UpToDate, summary.Skipped, summary.RolledBack, summary.Failed)
}

func triggerLabel(trigger model.Trigger) string {
	switch trigger {
	case model.TriggerSchedule:
		return "scheduled"
	case model.TriggerUpdateAll:
		return "update all"
	case model.TriggerRunNow:
		return "run now"
	case model.TriggerManual:
		return "manual"
	default:
		return "manual"
	}
}

func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}
