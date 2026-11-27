package scheduler

import (
	"testing"
	"time"

	"github.com/maxim/dockup/internal/model"
)

func testSchedule() model.ScheduleSettings {
	return model.ScheduleSettings{
		Enabled:       true,
		Mode:          model.ScheduleDaily,
		IntervalHours: 24,
		DailyAt:       "03:00",
		WindowEnabled: false,
		WindowStart:   "03:00",
		WindowEnd:     "05:00",
	}
}

func TestInWindow(t *testing.T) {
	loc := time.FixedZone("TEST", 3*3600)
	at := func(hour, minute int) time.Time {
		return time.Date(2026, 11, 27, hour, minute, 0, 0, loc)
	}

	tests := []struct {
		name   string
		at     time.Time
		sched  model.ScheduleSettings
		inside bool
	}{
		{name: "disabled", at: at(12, 0), sched: model.ScheduleSettings{}, inside: true},
		{name: "normal inside", at: at(3, 30), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "03:00", WindowEnd: "05:00"}, inside: true},
		{name: "normal start inclusive", at: at(3, 0), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "03:00", WindowEnd: "05:00"}, inside: true},
		{name: "normal end exclusive", at: at(5, 0), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "03:00", WindowEnd: "05:00"}, inside: false},
		{name: "normal before", at: at(2, 59), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "03:00", WindowEnd: "05:00"}, inside: false},
		{name: "cross midnight evening", at: at(23, 30), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "23:00", WindowEnd: "05:00"}, inside: true},
		{name: "cross midnight morning", at: at(4, 59), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "23:00", WindowEnd: "05:00"}, inside: true},
		{name: "cross midnight end", at: at(5, 0), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "23:00", WindowEnd: "05:00"}, inside: false},
		{name: "cross midnight midday", at: at(12, 0), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "23:00", WindowEnd: "05:00"}, inside: false},
		{name: "invalid window", at: at(12, 0), sched: model.ScheduleSettings{WindowEnabled: true, WindowStart: "bad", WindowEnd: "05:00"}, inside: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := InWindow(tc.at, tc.sched); got != tc.inside {
				t.Fatalf("InWindow(%s) = %v, want %v", tc.at.Format("15:04"), got, tc.inside)
			}
		})
	}
}

func TestNextRun(t *testing.T) {
	loc := time.FixedZone("TEST", 3*3600)
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 11, day, hour, minute, 0, 0, loc)
	}
	window := func(start, end string) model.ScheduleSettings {
		s := testSchedule()
		s.DailyAt = "02:00"
		s.WindowEnabled = true
		s.WindowStart = start
		s.WindowEnd = end
		return s
	}

	tests := []struct {
		name    string
		now     time.Time
		sched   model.ScheduleSettings
		lastRun time.Time
		want    time.Time
		ok      bool
	}{
		{
			name:  "disabled",
			now:   at(27, 12, 0),
			sched: model.ScheduleSettings{},
		},
		{
			name:  "daily later today",
			now:   at(27, 1, 0),
			sched: testSchedule(),
			want:  at(27, 3, 0),
			ok:    true,
		},
		{
			name:  "daily overdue",
			now:   at(27, 4, 0),
			sched: testSchedule(),
			want:  at(27, 3, 0),
			ok:    true,
		},
		{
			name:    "daily already ran today",
			now:     at(27, 4, 0),
			sched:   testSchedule(),
			lastRun: at(27, 3, 10),
			want:    at(28, 3, 0),
			ok:      true,
		},
		{
			name:    "daily ran yesterday",
			now:     at(27, 1, 0),
			sched:   testSchedule(),
			lastRun: at(26, 3, 10),
			want:    at(27, 3, 0),
			ok:      true,
		},
		{
			name:  "daily deferred into window",
			now:   at(27, 1, 0),
			sched: window("03:00", "05:00"),
			want:  at(27, 3, 0),
			ok:    true,
		},
		{
			name:  "daily window start defers to tomorrow after close",
			now:   at(27, 6, 0),
			sched: window("03:00", "05:00"),
			want:  at(28, 3, 0),
			ok:    true,
		},
		{
			name:    "daily window start defers to tomorrow after close with last run",
			now:     at(27, 6, 0),
			sched:   window("03:00", "05:00"),
			lastRun: at(26, 3, 10),
			want:    at(28, 3, 0),
			ok:      true,
		},
		{
			name:    "daily overdue inside window runs now",
			now:     at(27, 4, 0),
			sched:   window("03:00", "05:00"),
			lastRun: at(26, 3, 10),
			want:    at(27, 3, 0),
			ok:      true,
		},
		{
			name:  "interval from now when never run",
			now:   at(27, 12, 0),
			sched: intervalSchedule(24),
			want:  at(27, 12, 0),
			ok:    true,
		},
		{
			name:    "interval future",
			now:     at(27, 11, 0),
			sched:   intervalSchedule(2),
			lastRun: at(27, 10, 0),
			want:    at(27, 12, 0),
			ok:      true,
		},
		{
			name:    "interval overdue outside window",
			now:     at(27, 6, 0),
			sched:   intervalWindow(2, "03:00", "05:00"),
			lastRun: at(27, 2, 0),
			want:    at(28, 3, 0),
			ok:      true,
		},
		{
			name:    "interval due inside window",
			now:     at(27, 4, 0),
			sched:   intervalWindow(2, "03:00", "05:00"),
			lastRun: at(27, 2, 0),
			want:    at(27, 4, 0),
			ok:      true,
		},
		{
			name:    "cross midnight inside",
			now:     at(27, 23, 30),
			sched:   intervalWindow(1, "23:00", "05:00"),
			lastRun: at(27, 23, 0),
			want:    at(28, 0, 0),
			ok:      true,
		},
		{
			name:    "cross midnight outside defers to evening",
			now:     at(27, 6, 0),
			sched:   intervalWindow(1, "23:00", "05:00"),
			lastRun: at(27, 4, 0),
			want:    at(27, 23, 0),
			ok:      true,
		},
		{
			name:  "invalid daily time",
			now:   at(27, 1, 0),
			sched: model.ScheduleSettings{Enabled: true, Mode: model.ScheduleDaily, DailyAt: "25:00"},
		},
		{
			name:  "invalid interval",
			now:   at(27, 1, 0),
			sched: model.ScheduleSettings{Enabled: true, Mode: model.ScheduleInterval, IntervalHours: 0},
		},
		{
			name:  "unknown mode",
			now:   at(27, 1, 0),
			sched: model.ScheduleSettings{Enabled: true, Mode: "weekly"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NextRun(tc.now, tc.sched, tc.lastRun)
			if ok != tc.ok {
				t.Fatalf("NextRun ok = %v, want %v", ok, tc.ok)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("NextRun = %s, want %s", got.Format(time.RFC3339), tc.want.Format(time.RFC3339))
			}
		})
	}
}

func intervalSchedule(hours int) model.ScheduleSettings {
	return model.ScheduleSettings{
		Enabled:       true,
		Mode:          model.ScheduleInterval,
		IntervalHours: hours,
	}
}

func intervalWindow(hours int, start, end string) model.ScheduleSettings {
	s := intervalSchedule(hours)
	s.WindowEnabled = true
	s.WindowStart = start
	s.WindowEnd = end
	return s
}
