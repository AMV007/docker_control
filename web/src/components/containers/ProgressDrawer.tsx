import { useEffect, useMemo, useRef } from 'react'

import type { RunSnapshot, RunStep } from '../../api/types'
import { runTitle, stepLabel } from '../../lib/containerDisplay'
import type { StreamConnection } from '../../hooks/useRunStream'
import { Badge, type BadgeTone } from '../Badge'
import { Button } from '../Button'
import { Spinner } from '../Spinner'

interface ProgressDrawerProps {
  open: boolean
  run: RunSnapshot | null
  connection: StreamConnection
  onClose: () => void
}

function latestByContainer(steps: RunStep[]): RunStep[] {
  const latest = new Map<string, RunStep>()
  for (const step of steps) {
    if (step.container) {
      latest.set(step.container, step)
    }
  }
  return [...latest.values()]
}

function stepTone(step: RunStep): BadgeTone {
  if (step.status === 'failed') {
    return 'danger'
  }
  if (step.status === 'started') {
    return 'info'
  }
  if (step.step === 'rollback') {
    return 'warning'
  }
  if (step.step === 'check') {
    if (step.message === 'available') return 'warning'
    if (step.message === 'check-failed') return 'danger'
    return 'success'
  }
  return 'success'
}

function stepResult(step: RunStep): string {
  if (step.status === 'failed') return 'Failed'
  if (step.status === 'started') return 'Running'
  if (step.step === 'rollback') return 'Rolled back'
  if (step.step === 'cleanup') return 'Updated'
  if (step.step === 'check') {
    switch (step.message) {
      case 'available':
        return 'Update found'
      case 'up-to-date':
        return 'Up to date'
      case 'pinned':
        return 'Pinned'
      case 'local':
        return 'Local image'
      case 'check-failed':
        return 'Check failed'
      default:
        return 'Checked'
    }
  }
  return 'Done'
}

function clock(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime())
    ? ''
    : date.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function connectionMessage(connection: StreamConnection): string {
  if (connection === 'connecting') {
    return 'Connecting to live updates…'
  }
  if (connection === 'error') {
    return 'Live updates reconnecting…'
  }
  return 'Progress updates live'
}

function summaryLine(run: RunSnapshot): string {
  const summary = run.summary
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

export function ProgressDrawer({ open, run, connection, onClose }: ProgressDrawerProps) {
  const logRef = useRef<HTMLDivElement>(null)
  const latest = useMemo(() => latestByContainer(run?.steps ?? []), [run?.steps])
  const current = run && run.steps.length > 0 ? run.steps[run.steps.length - 1] : null
  const running = run?.state === 'running'

  useEffect(() => {
    const log = logRef.current
    if (log) {
      log.scrollTop = log.scrollHeight
    }
  }, [run?.steps.length])

  if (!open || !run) {
    return null
  }

  return (
    <aside className="du-drawer" aria-label="Run progress">
      <header className="du-drawer__header">
        <div>
          <p className="du-eyebrow">Live progress</p>
          <h2 className="du-drawer__title">{runTitle(run)}</h2>
        </div>
        <Badge
          tone={
            running
              ? 'warning'
              : run.state === 'failed'
                ? 'danger'
                : run.summary.failed > 0 || run.summary.rolledBack > 0
                  ? 'warning'
                  : 'success'
          }
        >
          {running ? 'Running' : run.state === 'failed' ? 'Failed' : 'Finished'}
        </Badge>
      </header>

      {running ? (
        <div className="du-drawer__current" aria-live="polite">
          <Spinner />
          <div>
            <p className="du-drawer__current-label">
              {current
                ? `${current.container ? `${current.container} · ` : ''}${stepLabel(current.step)}`
                : 'Preparing the run'}
            </p>
            <p className="du-drawer__current-meta">{connectionMessage(connection)}</p>
          </div>
        </div>
      ) : (
        <div className="du-drawer__summary">
          <p className="du-drawer__summary-line">{summaryLine(run)}</p>
          {run.error ? (
            <p className="du-form__error" role="alert">
              {run.error}
            </p>
          ) : null}
        </div>
      )}

      <section className="du-drawer__section" aria-labelledby="run-containers-title">
        <h3 id="run-containers-title">Containers</h3>
        {latest.length === 0 ? (
          <p className="du-muted">Waiting for the first container result.</p>
        ) : (
          <ul className="du-run-results">
            {latest.map((step) => (
              <li key={step.container}>
                <div>
                  <p className="du-run-results__name">{step.container}</p>
                  <p className="du-run-results__step">{stepLabel(step.step)}</p>
                </div>
                <Badge tone={stepTone(step)}>{stepResult(step)}</Badge>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section
        className="du-drawer__section du-drawer__section--log"
        aria-labelledby="run-log-title"
      >
        <h3 id="run-log-title">Activity log</h3>
        <div className="du-run-log" ref={logRef} tabIndex={0} aria-label="Run activity log">
          {run.steps.length === 0 ? (
            <p className="du-muted">No steps yet.</p>
          ) : (
            <ol>
              {run.steps.map((step, index) => (
                <li
                  key={`${step.time}-${index}`}
                  className={`du-run-log__item du-run-log__item--${step.status}`}
                >
                  <span className="du-run-log__time">{clock(step.time)}</span>
                  <span className="du-run-log__step">
                    {step.container ? <strong>{step.container}</strong> : null}
                    {step.container ? ' · ' : null}
                    {stepLabel(step.step)}
                    {step.message ? (
                      <span className="du-run-log__message"> — {step.message}</span>
                    ) : null}
                  </span>
                </li>
              ))}
            </ol>
          )}
        </div>
      </section>

      <footer className="du-drawer__footer">
        <Button
          type="button"
          variant="secondary"
          onClick={onClose}
          disabled={running}
          title={running ? 'Close is available when the run finishes' : undefined}
        >
          Close
        </Button>
      </footer>
    </aside>
  )
}
