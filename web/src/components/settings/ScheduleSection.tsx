import type { FieldErrors, Overview, Settings } from '../../api/types'
import { TextField } from '../TextField'
import { Toggle } from '../Toggle'
import {
  formatRunSummary,
  relativeTime,
  shortDateTime,
  timeZoneDisplay,
} from '../../lib/format'
import { runResultLabel, runResultTone, triggerLabel } from '../../lib/containerDisplay'
import { Badge } from '../Badge'

interface ScheduleSectionProps {
  settings: Settings
  overview: Overview | null
  errors: FieldErrors
  dirty: boolean
  onChange: (settings: Settings) => void
}

export function ScheduleSection({
  settings,
  overview,
  errors,
  dirty,
  onChange,
}: ScheduleSectionProps) {
  const schedule = settings.schedule
  const health = settings.health
  const patchSchedule = (patch: Partial<Settings['schedule']>) => {
    onChange({ ...settings, schedule: { ...schedule, ...patch } })
  }
  const patchHealth = (patch: Partial<Settings['health']>) => {
    onChange({ ...settings, health: { ...health, ...patch } })
  }

  const nextRun = overview?.schedule.nextRunAt
  const zone = nextRun && overview ? timeZoneDisplay(overview.timeZone, nextRun) : null
  const lastRun = overview?.lastRun
  const timeZone = overview?.timeZone ?? 'NAS local time'

  return (
    <div className="du-settings-section">
      <section className="du-settings-block" aria-labelledby="schedule-automatic">
        <div className="du-settings-block__head">
          <div>
            <h2 id="schedule-automatic">Automatic updates</h2>
            <p>Run checks and updates without opening DockUp.</p>
          </div>
          <Toggle
            checked={schedule.enabled}
            onChange={(enabled) => patchSchedule({ enabled })}
            label="Enable scheduler"
            ariaLabel="Enable scheduler"
          />
        </div>

        <div className="du-settings-fieldset">
          <div className="du-filter-tabs" role="group" aria-label="Schedule mode">
            <button
              type="button"
              className={
                schedule.mode === 'interval'
                  ? 'du-filter-tabs__tab du-filter-tabs__tab--active'
                  : 'du-filter-tabs__tab'
              }
              aria-pressed={schedule.mode === 'interval'}
              onClick={() => patchSchedule({ mode: 'interval' })}
            >
              Every N hours
            </button>
            <button
              type="button"
              className={
                schedule.mode === 'daily'
                  ? 'du-filter-tabs__tab du-filter-tabs__tab--active'
                  : 'du-filter-tabs__tab'
              }
              aria-pressed={schedule.mode === 'daily'}
              onClick={() => patchSchedule({ mode: 'daily' })}
            >
              Daily at
            </button>
          </div>

          {schedule.mode === 'interval' ? (
            <TextField
              label="Interval (hours)"
              type="number"
              min={1}
              max={168}
              step={1}
              value={schedule.intervalHours}
              error={errors['schedule.intervalHours']}
              hint="1–168 hours."
              onChange={(event) => patchSchedule({ intervalHours: Number(event.target.value) })}
            />
          ) : (
            <TextField
              label="Daily time"
              type="time"
              value={schedule.dailyAt}
              error={errors['schedule.dailyAt']}
              hint="NAS local time."
              onChange={(event) => patchSchedule({ dailyAt: event.target.value })}
            />
          )}
        </div>

        <div className="du-settings-window">
          <div className="du-settings-window__head">
            <div>
              <h3>Maintenance window</h3>
              <p>Automatic updates run only between these times. Manual actions always run.</p>
            </div>
            <Toggle
              checked={!schedule.windowEnabled}
              onChange={(allowAllDay) => patchSchedule({ windowEnabled: !allowAllDay })}
              label="Allow all day"
              ariaLabel="Allow automatic updates all day"
            />
          </div>
          <div className="du-settings-grid">
            <TextField
              label="Window start"
              type="time"
              value={schedule.windowStart}
              disabled={!schedule.windowEnabled}
              error={schedule.windowEnabled ? errors['schedule.windowStart'] : undefined}
              onChange={(event) => patchSchedule({ windowStart: event.target.value })}
            />
            <TextField
              label="Window end"
              type="time"
              value={schedule.windowEnd}
              disabled={!schedule.windowEnabled}
              error={schedule.windowEnabled ? errors['schedule.windowEnd'] : undefined}
              hint="A window may cross midnight."
              onChange={(event) => patchSchedule({ windowEnd: event.target.value })}
            />
          </div>
        </div>

        <div className="du-settings-preview">
          <div>
            <span className="du-settings-preview__label">Timezone</span>
            <strong>{timeZone}</strong>
          </div>
          <div>
            <span className="du-settings-preview__label">Next run</span>
            <strong>
              {!schedule.enabled
                ? 'Scheduler is disabled'
                : nextRun
                  ? `${shortDateTime(nextRun, overview?.timeZone)}${zone ? ` (${zone})` : ''}`
                  : 'No next run yet'}
            </strong>
          </div>
          <div>
            <span className="du-settings-preview__label">Last run</span>
            {lastRun ? (
              <span className="du-settings-preview__value">
                <Badge tone={runResultTone(lastRun.result)}>
                  {runResultLabel(lastRun.result)}
                </Badge>
                <span>
                  {relativeTime(lastRun.at)} · {triggerLabel(lastRun.trigger)} ·{' '}
                  {formatRunSummary(lastRun.summary)}
                </span>
              </span>
            ) : (
              <strong>No runs yet</strong>
            )}
          </div>
          {dirty ? (
            <p className="du-settings-preview__hint">
              Save changes to recalculate the scheduler preview.
            </p>
          ) : null}
        </div>
      </section>

      <section className="du-settings-block" aria-labelledby="schedule-health">
        <div className="du-settings-block__head">
          <div>
            <h2 id="schedule-health">Health checks</h2>
            <p>How long a recreated container has to become healthy before rollback.</p>
          </div>
        </div>
        <div className="du-settings-grid">
          <TextField
            label="Health timeout (seconds)"
            type="number"
            min={30}
            max={3600}
            step={1}
            value={health.timeoutSeconds}
            error={errors['health.timeoutSeconds']}
            hint="30–3600 seconds."
            onChange={(event) => patchHealth({ timeoutSeconds: Number(event.target.value) })}
          />
          <TextField
            label="Settle time (seconds)"
            type="number"
            min={5}
            max={600}
            step={1}
            value={health.settleSeconds}
            error={errors['health.settleSeconds']}
            hint="5–600 seconds of stability after the health check."
            onChange={(event) => patchHealth({ settleSeconds: Number(event.target.value) })}
          />
        </div>
      </section>
    </div>
  )
}
