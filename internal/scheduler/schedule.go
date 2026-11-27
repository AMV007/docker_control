package scheduler

import (
	"time"

	"github.com/maxim/dockup/internal/model"
)

// InWindow reports whether at is inside the maintenance window. The start is
// inclusive, the end is exclusive. A window may cross midnight.
func InWindow(at time.Time, schedule model.ScheduleSettings) bool {
	if !schedule.WindowEnabled {
		return true
	}
	start, ok := parseMinutes(schedule.WindowStart)
	if !ok {
		return true
	}
	end, ok := parseMinutes(schedule.WindowEnd)
	if !ok || start == end {
		return true
	}

	current := at.Hour()*60 + at.Minute()
	if start < end {
		return current >= start && current < end
	}
	return current >= start || current < end
}

// NextRun computes the next due time. A returned time at or before now means
// the run is due immediately. ok is false when the scheduler is disabled or
// the schedule is invalid.
func NextRun(now time.Time, schedule model.ScheduleSettings, lastRun time.Time) (time.Time, bool) {
	if !schedule.Enabled {
		return time.Time{}, false
	}

	var candidate time.Time
	switch schedule.Mode {
	case model.ScheduleDaily:
		at, ok := timeOfDay(now, schedule.DailyAt)
		if !ok {
			return time.Time{}, false
		}
		candidate = at
		if !lastRun.IsZero() && !lastRun.Before(candidate) {
			candidate = candidate.AddDate(0, 0, 1)
		}
	case model.ScheduleInterval:
		if schedule.IntervalHours < 1 {
			return time.Time{}, false
		}
		if lastRun.IsZero() {
			candidate = now
		} else {
			candidate = lastRun.Add(time.Duration(schedule.IntervalHours) * time.Hour)
		}
	default:
		return time.Time{}, false
	}

	if !InWindow(candidate, schedule) {
		candidate = nextWindowStart(candidate, schedule)
	}
	if candidate.Before(now) && !InWindow(now, schedule) {
		candidate = nextWindowStart(now, schedule)
	}
	return candidate, true
}

// nextWindowStart returns the first window start at or after at.
func nextWindowStart(at time.Time, schedule model.ScheduleSettings) time.Time {
	if !schedule.WindowEnabled {
		return at
	}
	start, ok := parseMinutes(schedule.WindowStart)
	if !ok {
		return at
	}
	if InWindow(at, schedule) {
		return at
	}

	startToday := time.Date(at.Year(), at.Month(), at.Day(), start/60, start%60, 0, 0, at.Location())
	if at.Before(startToday) {
		return startToday
	}
	return startToday.AddDate(0, 0, 1)
}

func timeOfDay(now time.Time, value string) (time.Time, bool) {
	minutes, ok := parseMinutes(value)
	if !ok {
		return time.Time{}, false
	}
	return time.Date(now.Year(), now.Month(), now.Day(), minutes/60, minutes%60, 0, 0, now.Location()), true
}

func parseMinutes(value string) (int, bool) {
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	hour := int(value[0]-'0')*10 + int(value[1]-'0')
	minute := int(value[3]-'0')*10 + int(value[4]-'0')
	if value[0] < '0' || value[0] > '9' || value[1] < '0' || value[1] > '9' ||
		value[3] < '0' || value[3] > '9' || value[4] < '0' || value[4] > '9' {
		return 0, false
	}
	if hour > 23 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}
