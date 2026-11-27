package model

import (
	"strings"
	"testing"
)

func TestDefaultSettingsAreValid(t *testing.T) {
	if errs := DefaultSettings().Validate(); errs != nil {
		t.Fatalf("default settings invalid: %v", errs)
	}
}

func TestSettingsValidation(t *testing.T) {
	valid := DefaultSettings()

	tests := []struct {
		name   string
		mutate func(*Settings)
		field  string
	}{
		{
			name:   "bad mode",
			mutate: func(s *Settings) { s.Schedule.Mode = "weekly" },
			field:  "schedule.mode",
		},
		{
			name:   "interval too small",
			mutate: func(s *Settings) { s.Schedule.IntervalHours = 0 },
			field:  "schedule.intervalHours",
		},
		{
			name:   "interval too large",
			mutate: func(s *Settings) { s.Schedule.IntervalHours = 169 },
			field:  "schedule.intervalHours",
		},
		{
			name:   "bad daily time",
			mutate: func(s *Settings) { s.Schedule.Mode = ScheduleDaily; s.Schedule.DailyAt = "25:00" },
			field:  "schedule.dailyAt",
		},
		{
			name:   "window start equals end",
			mutate: func(s *Settings) { s.Schedule.WindowEnd = s.Schedule.WindowStart },
			field:  "schedule.windowEnd",
		},
		{
			name:   "bad window time",
			mutate: func(s *Settings) { s.Schedule.WindowStart = "3:00" },
			field:  "schedule.windowStart",
		},
		{
			name:   "health timeout too small",
			mutate: func(s *Settings) { s.Health.TimeoutSeconds = 10 },
			field:  "health.timeoutSeconds",
		},
		{
			name:   "settle too large",
			mutate: func(s *Settings) { s.Health.SettleSeconds = 601 },
			field:  "health.settleSeconds",
		},
		{
			name: "telegram without token",
			mutate: func(s *Settings) {
				s.Notifications.Telegram.Enabled = true
				s.Notifications.Telegram.ChatID = "123"
			},
			field: "notifications.telegram.token",
		},
		{
			name: "telegram without chat",
			mutate: func(s *Settings) {
				s.Notifications.Telegram.Enabled = true
				s.Notifications.Telegram.Token = "token"
			},
			field: "notifications.telegram.chatId",
		},
		{
			name: "webhook with bad url",
			mutate: func(s *Settings) {
				s.Notifications.Webhook.Enabled = true
				s.Notifications.Webhook.URL = "ftp://example.com"
			},
			field: "notifications.webhook.url",
		},
		{
			name: "registry host with scheme",
			mutate: func(s *Settings) {
				s.Registries = []RegistryCredential{{Host: "https://ghcr.io", Username: "u", Password: "p"}}
			},
			field: "registries[0].host",
		},
		{
			name: "registry without password",
			mutate: func(s *Settings) {
				s.Registries = []RegistryCredential{{Host: "ghcr.io", Username: "u"}}
			},
			field: "registries[0].password",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := valid
			settings.Registries = append([]RegistryCredential(nil), valid.Registries...)
			tt.mutate(&settings)

			errs := settings.Validate()
			if errs == nil {
				t.Fatal("expected validation error")
			}
			if _, ok := errs[tt.field]; !ok {
				t.Fatalf("expected error for %q, got %v", tt.field, errs)
			}
		})
	}
}

func TestSettingsMasked(t *testing.T) {
	settings := DefaultSettings()
	settings.Notifications.Telegram.Token = "secret-token"
	settings.Notifications.Webhook.Secret = "hook-secret"
	settings.Registries = []RegistryCredential{{Host: "ghcr.io", Username: "u", Password: "pw"}}

	masked := settings.Masked()

	if masked.Notifications.Telegram.Token != MaskedSecret {
		t.Fatalf("telegram token = %q", masked.Notifications.Telegram.Token)
	}
	if masked.Notifications.Webhook.Secret != MaskedSecret {
		t.Fatalf("webhook secret = %q", masked.Notifications.Webhook.Secret)
	}
	if masked.Registries[0].Password != MaskedSecret {
		t.Fatalf("registry password = %q", masked.Registries[0].Password)
	}
	if settings.Notifications.Telegram.Token != "secret-token" {
		t.Fatal("original settings were mutated")
	}
}

func TestSettingsMaskedKeepsEmptyRegistryList(t *testing.T) {
	masked := DefaultSettings().Masked()
	if masked.Registries == nil {
		t.Fatal("masked registries = nil, want an empty list")
	}
}

func TestSettingsMergeSecrets(t *testing.T) {
	old := DefaultSettings()
	old.Notifications.Telegram.Token = "old-token"
	old.Notifications.Webhook.Secret = "old-secret"
	old.Registries = []RegistryCredential{{Host: "ghcr.io", Username: "u", Password: "old-pw"}}

	updated := old.Masked()
	updated.Notifications.Webhook.Secret = ""
	updated.Registries[0].Password = "new-pw"
	updated.MergeSecrets(old)

	if updated.Notifications.Telegram.Token != "old-token" {
		t.Fatalf("telegram token = %q", updated.Notifications.Telegram.Token)
	}
	if updated.Notifications.Webhook.Secret != "old-secret" {
		t.Fatalf("webhook secret = %q", updated.Notifications.Webhook.Secret)
	}
	if updated.Registries[0].Password != "new-pw" {
		t.Fatalf("registry password = %q", updated.Registries[0].Password)
	}
}

func TestSettingsMergeSecretsMissingOld(t *testing.T) {
	settings := DefaultSettings()
	settings.Registries = []RegistryCredential{{Host: "ghcr.io", Username: "u", Password: MaskedSecret}}

	settings.MergeSecrets(DefaultSettings())
	if settings.Registries[0].Password != "" {
		t.Fatalf("password = %q, want empty", settings.Registries[0].Password)
	}

	errs := settings.Validate()
	if errs == nil || !strings.Contains(errs["registries[0].password"], "required") {
		t.Fatalf("expected required password, got %v", errs)
	}
}
