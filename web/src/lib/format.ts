import type { RunSummary } from '../api/types'

const relative = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })
const timeZones = new Map<string, boolean>()

export function validDate(value?: string | null): Date | null {
  if (!value) {
    return null
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < 1970) {
    return null
  }
  return date
}

export function relativeTime(value?: string | null, now = Date.now()): string {
  const date = validDate(value)
  if (!date) {
    return 'Never'
  }
  const seconds = Math.round((date.getTime() - now) / 1000)
  const magnitude = Math.abs(seconds)
  if (magnitude < 45) {
    return relative.format(seconds, 'second')
  }
  const minutes = Math.round(seconds / 60)
  if (Math.abs(minutes) < 60) {
    return relative.format(minutes, 'minute')
  }
  const hours = Math.round(minutes / 60)
  if (Math.abs(hours) < 24) {
    return relative.format(hours, 'hour')
  }
  const days = Math.round(hours / 24)
  if (Math.abs(days) < 30) {
    return relative.format(days, 'day')
  }
  const months = Math.round(days / 30)
  if (Math.abs(months) < 12) {
    return relative.format(months, 'month')
  }
  return relative.format(Math.round(months / 12), 'year')
}

export function absoluteTime(value?: string | null): string | undefined {
  const date = validDate(value)
  if (!date) {
    return undefined
  }
  return date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

export function isTimeZone(value?: string | null): value is string {
  if (!value || value === 'Local') {
    return false
  }
  const cached = timeZones.get(value)
  if (cached !== undefined) {
    return cached
  }
  let valid = true
  try {
    new Intl.DateTimeFormat('en', { timeZone: value })
  } catch {
    valid = false
  }
  timeZones.set(value, valid)
  return valid
}

function offsetMinutes(value?: string | null): number | null {
  if (!value) {
    return null
  }
  const match = /(?:Z|([+-])(\d{2}):(\d{2}))$/.exec(value)
  if (!match) {
    return null
  }
  if (!match[1]) {
    return 0
  }
  const minutes = Number(match[2]) * 60 + Number(match[3])
  return match[1] === '-' ? -minutes : minutes
}

function offsetLabel(minutes: number): string {
  const sign = minutes < 0 ? '-' : '+'
  const absolute = Math.abs(minutes)
  return `UTC${sign}${String(Math.floor(absolute / 60)).padStart(2, '0')}:${String(
    absolute % 60,
  ).padStart(2, '0')}`
}

export function timeZoneDisplay(
  timeZone?: string | null,
  value?: string | null,
): string | null {
  if (isTimeZone(timeZone)) {
    return timeZone
  }
  const offset = offsetMinutes(value)
  return offset === null ? timeZone || null : offsetLabel(offset)
}

export function shortDateTime(value?: string | null, timeZone?: string | null): string {
  const date = validDate(value)
  if (!date) {
    return 'Not scheduled'
  }
  const options: Intl.DateTimeFormatOptions = {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }
  if (isTimeZone(timeZone)) {
    return date.toLocaleString('en', { ...options, timeZone })
  }
  const offset = offsetMinutes(value)
  if (offset !== null) {
    const shifted = new Date(date.getTime() + offset * 60_000)
    return shifted.toLocaleString('en', { ...options, timeZone: 'UTC' })
  }
  return date.toLocaleString('en', options)
}


export function shortDigest(value?: string | null, length = 12): string {
  if (!value) {
    return '—'
  }
  const digest = value.includes(':') ? value.split(':').at(-1) ?? value : value
  return digest.length > length + 2 ? `${digest.slice(0, length)}…` : digest
}

export function formatUptime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) {
    return '—'
  }
  const total = Math.floor(seconds)
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  if (days > 0) {
    return `${days}d ${hours}h`
  }
  if (hours > 0) {
    return `${hours}h ${minutes}m`
  }
  if (minutes > 0) {
    return `${minutes}m`
  }
  return `${total}s`
}

export function formatRunSummary(summary?: RunSummary): string {
  if (!summary) {
    return 'No results yet'
  }
  const parts: string[] = []
  if (summary.checked > 0) parts.push(`${summary.checked} checked`)
  if ((summary.outdated ?? 0) > 0) parts.push(`${summary.outdated} outdated`)
  if (summary.updated > 0) parts.push(`${summary.updated} updated`)
  if (summary.upToDate > 0) parts.push(`${summary.upToDate} current`)
  if (summary.rolledBack > 0) parts.push(`${summary.rolledBack} rolled back`)
  if (summary.failed > 0) parts.push(`${summary.failed} failed`)
  if (summary.skipped > 0) parts.push(`${summary.skipped} skipped`)
  return parts.length > 0 ? parts.join(' · ') : 'No containers processed'
}

export function formatDuration(milliseconds: number): string {
  if (!Number.isFinite(milliseconds) || milliseconds < 0) {
    return '—'
  }
  if (milliseconds < 1000) {
    return `${milliseconds} ms`
  }
  const seconds = Math.round(milliseconds / 1000)
  if (seconds < 60) {
    return `${seconds}s`
  }
  const minutes = Math.floor(seconds / 60)
  return `${minutes}m ${seconds % 60}s`
}
