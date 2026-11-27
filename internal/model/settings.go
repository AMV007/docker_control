package model

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// MaskedSecret replaces secret values in API responses.
const MaskedSecret = "********"

// DefaultHistoryLimit is the number of update entries kept in the store.
const DefaultHistoryLimit = 1000

// Settings is the full application configuration.
type Settings struct {
	Schedule      ScheduleSettings     `json:"schedule"`
	Health        HealthSettings       `json:"health"`
	Notifications NotificationSettings `json:"notifications"`
	Registries    []RegistryCredential `json:"registries"`
}

// ScheduleSettings controls automatic runs.
type ScheduleSettings struct {
	Enabled       bool   `json:"enabled"`
	Mode          string `json:"mode"`
	IntervalHours int    `json:"intervalHours"`
	DailyAt       string `json:"dailyAt"`
	WindowEnabled bool   `json:"windowEnabled"`
	WindowStart   string `json:"windowStart"`
	WindowEnd     string `json:"windowEnd"`
}

// Schedule modes.
const (
	ScheduleInterval = "interval"
	ScheduleDaily    = "daily"
)

// HealthSettings controls post-update verification.
type HealthSettings struct {
	TimeoutSeconds int `json:"timeoutSeconds"`
	SettleSeconds  int `json:"settleSeconds"`
}

// NotificationSettings selects channels and events.
type NotificationSettings struct {
	DSM      DSMChannel         `json:"dsm"`
	Telegram TelegramChannel    `json:"telegram"`
	Webhook  WebhookChannel     `json:"webhook"`
	Events   NotificationEvents `json:"events"`
}

// DSMChannel uses synodsmnotify.
type DSMChannel struct {
	Enabled bool `json:"enabled"`
}

// TelegramChannel delivers through the Telegram Bot API.
type TelegramChannel struct {
	Enabled bool   `json:"enabled"`
	Token   string `json:"token"`
	ChatID  string `json:"chatId"`
}

// WebhookChannel posts JSON to a user-provided URL.
type WebhookChannel struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Secret  string `json:"secret"`
}

// NotificationEvents selects which events produce messages.
type NotificationEvents struct {
	Installed   bool `json:"installed"`
	Failures    bool `json:"failures"`
	CheckErrors bool `json:"checkErrors"`
}

// RegistryCredential is basic auth for one registry host.
type RegistryCredential struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// DefaultSettings returns the initial configuration.
func DefaultSettings() Settings {
	return Settings{
		Schedule: ScheduleSettings{
			Enabled:       false,
			Mode:          ScheduleInterval,
			IntervalHours: 24,
			DailyAt:       "03:00",
			WindowEnabled: true,
			WindowStart:   "03:00",
			WindowEnd:     "05:00",
		},
		Health: HealthSettings{
			TimeoutSeconds: 180,
			SettleSeconds:  30,
		},
		Notifications: NotificationSettings{
			Events: NotificationEvents{
				Installed:   true,
				Failures:    true,
				CheckErrors: false,
			},
		},
		Registries: []RegistryCredential{},
	}
}

// FieldErrors maps a settings field to a human-readable validation error.
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	if len(e) == 0 {
		return ""
	}
	parts := make([]string, 0, len(e))
	for field, msg := range e {
		parts = append(parts, field+": "+msg)
	}
	return strings.Join(parts, "; ")
}

var timeOfDay = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Validate checks the settings and returns per-field errors.
func (s Settings) Validate() FieldErrors {
	errs := FieldErrors{}

	if s.Schedule.Mode != ScheduleInterval && s.Schedule.Mode != ScheduleDaily {
		errs["schedule.mode"] = "must be interval or daily"
	}
	if s.Schedule.Mode == ScheduleInterval {
		if s.Schedule.IntervalHours < 1 || s.Schedule.IntervalHours > 168 {
			errs["schedule.intervalHours"] = "must be between 1 and 168"
		}
	}
	if s.Schedule.Mode == ScheduleDaily && !timeOfDay.MatchString(s.Schedule.DailyAt) {
		errs["schedule.dailyAt"] = "must be a valid HH:MM time"
	}
	if s.Schedule.WindowEnabled {
		if !timeOfDay.MatchString(s.Schedule.WindowStart) {
			errs["schedule.windowStart"] = "must be a valid HH:MM time"
		}
		if !timeOfDay.MatchString(s.Schedule.WindowEnd) {
			errs["schedule.windowEnd"] = "must be a valid HH:MM time"
		}
		if s.Schedule.WindowStart == s.Schedule.WindowEnd && timeOfDay.MatchString(s.Schedule.WindowStart) {
			errs["schedule.windowEnd"] = "must differ from the start time"
		}
	}

	if s.Health.TimeoutSeconds < 30 || s.Health.TimeoutSeconds > 3600 {
		errs["health.timeoutSeconds"] = "must be between 30 and 3600 seconds"
	}
	if s.Health.SettleSeconds < 5 || s.Health.SettleSeconds > 600 {
		errs["health.settleSeconds"] = "must be between 5 and 600 seconds"
	}

	if s.Notifications.Telegram.Enabled {
		if strings.TrimSpace(s.Notifications.Telegram.Token) == "" {
			errs["notifications.telegram.token"] = "is required when Telegram is enabled"
		}
		if strings.TrimSpace(s.Notifications.Telegram.ChatID) == "" {
			errs["notifications.telegram.chatId"] = "is required when Telegram is enabled"
		}
	}
	if s.Notifications.Webhook.Enabled {
		if msg := validateHTTPURL(s.Notifications.Webhook.URL); msg != "" {
			errs["notifications.webhook.url"] = msg
		}
	}

	for i, cred := range s.Registries {
		prefix := fmt.Sprintf("registries[%d]", i)
		host := strings.TrimSpace(cred.Host)
		switch {
		case host == "":
			errs[prefix+".host"] = "is required"
		case strings.Contains(host, "://") || strings.Contains(host, "/"):
			errs[prefix+".host"] = "must be a registry host without scheme or path"
		}
		if strings.TrimSpace(cred.Username) == "" {
			errs[prefix+".username"] = "is required"
		}
		if strings.TrimSpace(cred.Password) == "" {
			errs[prefix+".password"] = "is required"
		}
	}

	if len(errs) == 0 {
		return nil
	}
	return errs
}

func validateHTTPURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "must be a valid http(s) URL"
	}
	return ""
}

// Masked returns a copy safe to send to the browser.
func (s Settings) Masked() Settings {
	out := s
	out.Notifications.Telegram.Token = mask(s.Notifications.Telegram.Token)
	out.Notifications.Webhook.Secret = mask(s.Notifications.Webhook.Secret)
	out.Registries = append(make([]RegistryCredential, 0, len(s.Registries)), s.Registries...)
	for i := range out.Registries {
		out.Registries[i].Password = mask(out.Registries[i].Password)
	}
	return out
}

func mask(value string) string {
	if value == "" {
		return ""
	}
	return MaskedSecret
}

// MergeSecrets keeps existing secrets when the update contains masked or empty values.
func (s *Settings) MergeSecrets(old Settings) {
	if s.Notifications.Telegram.Token == "" || s.Notifications.Telegram.Token == MaskedSecret {
		s.Notifications.Telegram.Token = old.Notifications.Telegram.Token
	}
	if s.Notifications.Webhook.Secret == "" || s.Notifications.Webhook.Secret == MaskedSecret {
		s.Notifications.Webhook.Secret = old.Notifications.Webhook.Secret
	}
	for i := range s.Registries {
		cred := &s.Registries[i]
		if cred.Password != "" && cred.Password != MaskedSecret {
			continue
		}
		merged := false
		for _, existing := range old.Registries {
			if existing.Host == cred.Host && existing.Username == cred.Username {
				cred.Password = existing.Password
				merged = true
				break
			}
		}
		if !merged {
			cred.Password = ""
		}
	}
}
