import type { CheckResult, RunSnapshot, RunStep, UpdateStatus } from '../api/types'
import { relativeTime, validDate } from './format'
import type { BadgeTone } from './statusTone'

const STATE_LABELS: Record<string, string> = {
  running: 'Running',
  exited: 'Stopped',
  paused: 'Paused',
  restarting: 'Restarting',
  created: 'Created',
  dead: 'Dead',
  removing: 'Removing',
}

const HEALTH_LABELS: Record<string, string> = {
  healthy: 'healthy',
  unhealthy: 'unhealthy',
  starting: 'starting',
}

const STATUS_DISPLAY: Record<UpdateStatus, { label: string; tone: BadgeTone }> = {
  unknown: { label: 'Not checked', tone: 'neutral' },
  'up-to-date': { label: 'Up to date', tone: 'success' },
  available: { label: 'Update available', tone: 'warning' },
  'check-failed': { label: 'Check failed', tone: 'danger' },
  pinned: { label: 'Pinned', tone: 'neutral' },
  local: { label: 'Local image', tone: 'neutral' },
}

const STEP_LABELS: Record<string, string> = {
  list: 'Listing containers',
  check: 'Checking registry',
  inspect: 'Inspecting container',
  pull: 'Pulling image',
  stop: 'Stopping container',
  rename: 'Renaming previous container',
  network: 'Restoring network',
  create: 'Creating container',
  start: 'Starting container',
  health: 'Waiting for health',
  cleanup: 'Cleaning up',
  rollback: 'Rolling back',
}

export function stateLabel(state: string): string {
  return STATE_LABELS[state] ?? (state ? state : 'Unknown')
}

export function stateTone(state: string, health: string): BadgeTone {
  if (health === 'unhealthy') {
    return 'danger'
  }
  switch (state) {
    case 'running':
      return 'success'
    case 'paused':
    case 'restarting':
      return 'warning'
    case 'dead':
      return 'danger'
    default:
      return 'neutral'
  }
}

export function healthLabel(health: string): string | null {
  if (!health || health === 'none' || health === 'no-healthcheck') {
    return null
  }
  return HEALTH_LABELS[health] ?? health
}

export function updateStatusDisplay(check: CheckResult): { label: string; tone: BadgeTone } {
  const status = check.status || 'unknown'
  return STATUS_DISPLAY[status as UpdateStatus] ?? STATUS_DISPLAY.unknown
}

export function historyStatusDisplay(status: string): { label: string; tone: BadgeTone } {
  switch (status) {
    case 'success':
      return { label: 'Success', tone: 'success' }
    case 'rolled_back':
      return { label: 'Rolled back', tone: 'warning' }
    case 'failed':
      return { label: 'Failed', tone: 'danger' }
    case 'skipped':
      return { label: 'Skipped', tone: 'neutral' }
    default:
      return { label: status || 'Unknown', tone: 'neutral' }
  }
}

export function checkError(check: CheckResult): string | null {
  const message = check.error?.trim()
  if (message) {
    return message
  }
  if (check.status === 'check-failed') {
    return 'Check failed'
  }
  return null
}

export function checkSummary(check: CheckResult): string {
  if (validDate(check.checkedAt)) {
    return `Checked ${relativeTime(check.checkedAt)}`
  }
  return check.status === 'check-failed' ? 'Check time unavailable' : 'Not checked yet'
}

export function stepLabel(step: string): string {
  return STEP_LABELS[step] ?? step
}

export interface ContainerActivity {
  step: RunStep
  status: 'checking' | 'updating' | 'failed'
}

export function containerActivity(run: RunSnapshot | null): Map<string, ContainerActivity> {
  const activity = new Map<string, ContainerActivity>()
  if (!run || run.state !== 'running') {
    return activity
  }
  const latest = new Map<string, RunStep>()
  for (const step of run.steps) {
    if (step.container) {
      latest.set(step.container, step)
    }
  }
  for (const [container, step] of latest) {
    if (step.step === 'rollback' || step.status === 'failed') {
      activity.set(container, { step, status: 'failed' })
      continue
    }
    if (step.status !== 'started') {
      continue
    }
    activity.set(container, {
      step,
      status: step.step === 'check' ? 'checking' : 'updating',
    })
  }
  return activity
}

export function runTitle(run: RunSnapshot): string {
  switch (run.kind) {
    case 'check':
      return 'Container check'
    case 'update':
      return 'Container update'
    default:
      return 'Checks and updates'
  }
}

export function triggerLabel(trigger?: string): string {
  switch (trigger) {
    case 'manual':
      return 'Manual'
    case 'schedule':
      return 'Scheduled'
    case 'update-all':
      return 'Update all'
    case 'run-now':
      return 'Run now'
    default:
      return ''
  }
}

export function runResultLabel(result?: string): string {
  switch (result) {
    case 'success':
      return 'Completed'
    case 'completed-with-errors':
      return 'Completed with errors'
    case 'failed':
      return 'Failed'
    default:
      return 'Not run yet'
  }
}

export function runResultTone(result?: string): BadgeTone {
  switch (result) {
    case 'success':
      return 'success'
    case 'completed-with-errors':
      return 'warning'
    case 'failed':
      return 'danger'
    default:
      return 'neutral'
  }
}
