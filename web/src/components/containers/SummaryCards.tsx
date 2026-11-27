import type { Container, Overview, RunSnapshot } from '../../api/types'
import { runResultLabel, runResultTone, triggerLabel } from '../../lib/containerDisplay'
import { isProblem } from '../../lib/problems'
import {
  formatRunSummary,
  relativeTime,
  shortDateTime,
  timeZoneDisplay,
} from '../../lib/format'
import { Badge } from '../Badge'

interface SummaryCardsProps {
  containers: Container[]
  overview: Overview
  lastRun: RunSnapshot | null
  loading: boolean
}

function resultFromRun(run: RunSnapshot): string {
  if (run.state === 'failed') {
    return 'failed'
  }
  return run.summary.failed > 0 || run.summary.rolledBack > 0 ? 'completed-with-errors' : 'success'
}

function StatCard({
  label,
  value,
  detail,
  tone,
  loading,
}: {
  label: string
  value: number
  detail: string
  tone?: 'brand' | 'warning' | 'danger'
  loading: boolean
}) {
  return (
    <div className={`du-stat${tone ? ` du-stat--${tone}` : ''}`}>
      <p className="du-stat__label">{label}</p>
      {loading ? (
        <span className="du-skeleton du-skeleton--value" />
      ) : (
        <p className="du-stat__value">{value}</p>
      )}
      <p className="du-stat__detail">{detail}</p>
    </div>
  )
}

export function SummaryCards({ containers, overview, lastRun, loading }: SummaryCardsProps) {
  const enabled = containers.filter((container) => container.autoUpdate).length
  const updates = containers.filter((container) => container.check.status === 'available').length
  const lastRunProblems = new Set(overview.lastRun?.problems ?? [])
  const problems = containers.filter((container) => isProblem(container, lastRunProblems)).length
  const finishedRun = lastRun && lastRun.state !== 'running' ? lastRun : null
  const persistedRun = overview.lastRun
  const lastSummary = finishedRun?.summary ?? persistedRun?.summary
  const lastResult = finishedRun ? resultFromRun(finishedRun) : persistedRun?.result
  const lastTime = finishedRun?.finishedAt ?? finishedRun?.startedAt ?? persistedRun?.at
  const lastTrigger = finishedRun?.trigger ?? persistedRun?.trigger
  const lastTitle = lastTime ? relativeTime(lastTime) : 'No runs yet'
  const lastDetail = lastTime
    ? [triggerLabel(lastTrigger), formatRunSummary(lastSummary)].filter(Boolean).join(' · ')
    : 'No run has completed yet'

  return (
    <section className="du-stats" aria-label="Container summary">
      <StatCard
        label="Containers"
        value={containers.length}
        detail="Discovered in Docker"
        loading={loading}
      />
      <StatCard
        label="Auto-update on"
        value={enabled}
        detail="Enabled containers"
        tone="brand"
        loading={loading}
      />
      <StatCard
        label="Updates available"
        value={updates}
        detail={updates > 0 ? 'Ready to install' : 'Everything current'}
        tone={updates > 0 ? 'warning' : undefined}
        loading={loading}
      />
      <StatCard
        label="Problems"
        value={problems}
        detail={problems > 0 ? 'Checks or recent runs' : 'No open problems'}
        tone={problems > 0 ? 'danger' : undefined}
        loading={loading}
      />
      <div className="du-stat du-stat--last">
        <div className="du-stat__last-head">
          <p className="du-stat__label">Last run</p>
          {!loading && lastResult ? (
            <Badge tone={runResultTone(lastResult)}>{runResultLabel(lastResult)}</Badge>
          ) : null}
        </div>
        {loading ? (
          <span className="du-skeleton du-skeleton--line" />
        ) : (
          <p className="du-stat__last-title">{lastTitle}</p>
        )}
        <p className="du-stat__detail">
          {loading ? 'Loading history' : lastDetail}
        </p>
      </div>
    </section>
  )
}

export function SchedulerStatus({
  overview,
  running,
}: {
  overview: Overview | null
  running: boolean
}) {
  if (running) {
    return (
      <Badge tone="warning" dot>
        Run in progress
      </Badge>
    )
  }
  if (!overview) {
    return <span className="du-skeleton du-skeleton--chip" />
  }
  if (!overview.schedule.enabled) {
    return (
      <Badge tone="neutral" dot>
        Schedule off
      </Badge>
    )
  }
  const nextRun = overview.schedule.nextRunAt
  const zone = nextRun ? timeZoneDisplay(overview.timeZone, nextRun) : null
  return (
    <Badge tone={nextRun ? 'info' : 'warning'} dot>
      {nextRun
        ? `Next run ${shortDateTime(nextRun, overview.timeZone)}${zone ? ` (${zone})` : ''}`
        : 'Next run not scheduled'}
    </Badge>
  )
}
