import type { FieldErrors, Settings } from '../api/types'

export type SettingsTab = 'schedule' | 'notifications' | 'registries' | 'security' | 'about'

export const SETTINGS_TABS: { id: SettingsTab; label: string }[] = [
  { id: 'schedule', label: 'Schedule' },
  { id: 'notifications', label: 'Notifications' },
  { id: 'registries', label: 'Registries' },
  { id: 'security', label: 'Security' },
  { id: 'about', label: 'About' },
]

const TIME_PATTERN = /^([01][0-9]|2[0-3]):[0-5][0-9]$/

export function isTimeOfDay(value: string): boolean {
  return TIME_PATTERN.test(value)
}

export function cloneSettings(settings: Settings): Settings {
  return {
    schedule: { ...settings.schedule },
    health: { ...settings.health },
    notifications: {
      dsm: { ...settings.notifications.dsm },
      telegram: { ...settings.notifications.telegram },
      webhook: { ...settings.notifications.webhook },
      events: { ...settings.notifications.events },
    },
    registries: settings.registries.map((credential) => ({ ...credential })),
  }
}

export function validateSettings(settings: Settings): FieldErrors {
  const errors: FieldErrors = {}
  const schedule = settings.schedule
  if (schedule.mode !== 'interval' && schedule.mode !== 'daily') {
    errors['schedule.mode'] = 'Choose interval or daily.'
  }
  if (schedule.mode === 'interval') {
    if (
      !Number.isInteger(schedule.intervalHours) ||
      schedule.intervalHours < 1 ||
      schedule.intervalHours > 168
    ) {
      errors['schedule.intervalHours'] = 'Use a whole number from 1 to 168.'
    }
  }
  if (schedule.mode === 'daily' && !isTimeOfDay(schedule.dailyAt)) {
    errors['schedule.dailyAt'] = 'Use HH:MM.'
  }
  if (schedule.windowEnabled) {
    if (!isTimeOfDay(schedule.windowStart)) {
      errors['schedule.windowStart'] = 'Use HH:MM.'
    }
    if (!isTimeOfDay(schedule.windowEnd)) {
      errors['schedule.windowEnd'] = 'Use HH:MM.'
    }
    if (isTimeOfDay(schedule.windowStart) && schedule.windowStart === schedule.windowEnd) {
      errors['schedule.windowEnd'] = 'End must differ from start.'
    }
  }

  if (
    !Number.isInteger(settings.health.timeoutSeconds) ||
    settings.health.timeoutSeconds < 30 ||
    settings.health.timeoutSeconds > 3600
  ) {
    errors['health.timeoutSeconds'] = 'Use a whole number from 30 to 3600.'
  }
  if (
    !Number.isInteger(settings.health.settleSeconds) ||
    settings.health.settleSeconds < 5 ||
    settings.health.settleSeconds > 600
  ) {
    errors['health.settleSeconds'] = 'Use a whole number from 5 to 600.'
  }

  const notifications = settings.notifications
  if (notifications.telegram.enabled) {
    if (!notifications.telegram.token.trim()) {
      errors['notifications.telegram.token'] = 'Required when Telegram is enabled.'
    }
    if (!notifications.telegram.chatId.trim()) {
      errors['notifications.telegram.chatId'] = 'Required when Telegram is enabled.'
    }
  }
  if (notifications.webhook.enabled) {
    const valid = (() => {
      try {
        const url = new URL(notifications.webhook.url.trim())
        return (url.protocol === 'http:' || url.protocol === 'https:') && Boolean(url.host)
      } catch {
        return false
      }
    })()
    if (!valid) {
      errors['notifications.webhook.url'] = 'Use a valid http(s) URL.'
    }
  }

  settings.registries.forEach((credential, index) => {
    const prefix = `registries[${index}]`
    const host = credential.host.trim()
    if (!host) {
      errors[`${prefix}.host`] = 'Required.'
    } else if (host.includes('://') || host.includes('/')) {
      errors[`${prefix}.host`] = 'Use a host without scheme or path.'
    }
    if (!credential.username.trim()) {
      errors[`${prefix}.username`] = 'Required.'
    }
    if (!credential.password.trim()) {
      errors[`${prefix}.password`] = 'Required.'
    }
  })

  return errors
}

export function settingsTabForField(field: string): SettingsTab {
  if (field.startsWith('schedule.') || field.startsWith('health.')) {
    return 'schedule'
  }
  if (field.startsWith('notifications.')) {
    return 'notifications'
  }
  if (field.startsWith('registries')) {
    return 'registries'
  }
  return 'schedule'
}

export function firstErrorTab(errors: FieldErrors): SettingsTab | null {
  const fields = Object.keys(errors)
  return fields.length ? settingsTabForField(fields[0]) : null
}
