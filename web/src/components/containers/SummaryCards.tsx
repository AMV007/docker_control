import type { Container, Overview, RunSnapshot, RunSummary } from '../../api/types'
import { runResultLabel, runResultTone } from '../../lib/containerDisplay'
import { relativeTime, shortDateTime } from '../../lib/format'
import { Badge } from '../Badge'

interface SummaryCardsProps {
  containers: Container[]
  overview: Overview | null
  lastRun: RunSnapshot | null
  loading: boolean
}

function summaryParts(summary?: RunSummary): string {
  if (!summary) {
    return 'No results yet'
  }
  const parts: string[] = []
  if (summary.checked > 0) parts.push(`${summary.checked} checked`)
  if (summary.outdated) parts.push(`${summary.outdated} outdated`)
  if (summary.updated > 0) parts.push(`${summary.updated} updated`)
  if (summary.upToDate > 0) parts.push(`${summary.upToDate} current`)
  if (summary.rolledBack > 0) parts.push(`${summary.rolledBack} rolled back`)
  if (summary.failed > 0) parts.push(`${summary.failed} failed`)
  if (summary.skipped > 0) parts.push(`${summary.skipped} skipped`)
  return parts.length > 0 ? parts.join(' · ') : 'No containers processed'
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
  const checkProblems = containers.filter(
    (container) => container.check.status === 'check-failed',
  ).length
  const finishedRun = lastRun && lastRun.state !== 'running' ? lastRun : null
  const scheduledSummary = overview?.schedule.lastSummary
  const lastSummary = finishedRun?.summary ?? scheduledSummary
  const runProblems = (lastSummary?.failed ?? 0) + (lastSummary?.rolledBack ?? 0)
  const problems = checkProblems + runProblems

  const lastResult = finishedRun ? resultFromRun(finishedRun) : overview?.schedule.lastResult
  const lastTime = finishedRun?.finishedAt ?? finishedRun?.startedAt ?? overview?.schedule.lastRunAt
  const lastTitle = lastTime ? relativeTime(lastTime) : 'No runs yet'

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
          {loading
            ? 'Loading history'
            : lastTime
              ? summaryParts(lastSummary)
              : 'Automatic runs have not started yet'}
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
  return (
    <Badge tone={overview.schedule.nextRunAt ? 'info' : 'warning'} dot>
      {overview.schedule.nextRunAt
        ? `Next run ${shortDateTime(overview.schedule.nextRunAt)}`
        : 'Next run not scheduled'}
    </Badge>
  )
}
