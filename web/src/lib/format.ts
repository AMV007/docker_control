const relative = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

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

export function shortDateTime(value?: string | null): string {
  const date = validDate(value)
  if (!date) {
    return 'Not scheduled'
  }
  return date.toLocaleString(undefined, {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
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
