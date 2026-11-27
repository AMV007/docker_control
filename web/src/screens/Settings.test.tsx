import { fireEvent, screen, waitFor, within } from '@testing-library/react'

import type { Overview, Settings } from '../api/types'
import { jsonResponse, mockFetch, session } from '../test/http'
import { renderApp } from '../test/renderApp'

const NOW = '2026-11-27T11:00:00Z'
const MASK = '********'

const defaultSettings: Settings = {
  schedule: {
    enabled: false,
    mode: 'interval',
    intervalHours: 24,
    dailyAt: '03:00',
    windowEnabled: true,
    windowStart: '03:00',
    windowEnd: '05:00',
  },
  health: { timeoutSeconds: 180, settleSeconds: 30 },
  notifications: {
    dsm: { enabled: false },
    telegram: { enabled: false, token: '', chatId: '' },
    webhook: { enabled: false, url: '', secret: MASK },
    events: { installed: true, failures: true, checkErrors: false },
  },
  registries: [],
}

const defaultOverview: Overview = {
  version: '0.1.0',
  demo: false,
  timeZone: 'Europe/Moscow',
  now: NOW,
  uptimeSeconds: 3660,
  dataPath: '/volume1/dockup/dockup.db',
  logPath: '/volume1/dockup/dockup.log',
  docker: {
    connected: true,
    version: '28.0.0',
    apiVersion: '1.47',
    os: 'linux',
    arch: 'amd64',
  },
  counts: { total: 2, enabled: 1, updatesAvailable: 1, problems: 0 },
  schedule: { enabled: false, mode: 'interval' },
  lastRun: {
    at: NOW,
    kind: 'check-update',
    trigger: 'schedule',
    result: 'success',
    summary: { checked: 2, updated: 1, upToDate: 1, rolledBack: 0, failed: 0, skipped: 0 },
  },
  notifications: {
    webhook: { channel: 'webhook', ok: false, error: 'HTTP 500', lastAttempt: NOW },
  },
  dsmAvailable: true,
}

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function masked(settings: Settings): Settings {
  const next = clone(settings)
  if (next.notifications.telegram.token) {
    next.notifications.telegram.token = MASK
  }
  if (next.notifications.webhook.secret) {
    next.notifications.webhook.secret = MASK
  }
  next.registries = next.registries.map((credential) => ({
    ...credential,
    password: credential.password ? MASK : '',
  }))
  return next
}

interface InstallOptions {
  settings?: Settings
  overview?: Overview
  saveFields?: Record<string, string>
  failTest?: boolean
}

function install(options: InstallOptions = {}) {
  let settings = clone(options.settings ?? defaultSettings)
  const overview = clone(options.overview ?? defaultOverview)
  const saveCalls: Settings[] = []
  const testCalls: string[] = []
  const registryCalls: Record<string, unknown>[] = []
  const passwordCalls: { currentPassword: string; newPassword: string }[] = []
  let logoutCalls = 0

  const fetchMock = mockFetch((url, init) => {
    const method = init.method ?? 'GET'
    if (url === '/api/session') {
      return jsonResponse({ ...session, authenticated: true, timeZone: 'Europe/Moscow' })
    }
    if (url === '/api/settings' && method === 'GET') {
      return jsonResponse(masked(settings))
    }
    if (url === '/api/settings' && method === 'PUT') {
      const body = JSON.parse(String(init.body)) as Settings
      saveCalls.push(clone(body))
      if (options.saveFields) {
        return jsonResponse(
          { error: 'settings validation failed', code: 'validation_error', fields: options.saveFields },
          { status: 400 },
        )
      }
      settings = clone(body)
      return jsonResponse(masked(settings))
    }
    if (url.startsWith('/api/overview')) {
      return jsonResponse(overview)
    }
    if (url.startsWith('/api/settings/test/')) {
      testCalls.push(url.split('/').at(-1) ?? '')
      if (options.failTest) {
        return jsonResponse({ error: 'Telegram rejected the token' }, { status: 502 })
      }
      return jsonResponse({ ok: true })
    }
    if (url === '/api/registries/test') {
      registryCalls.push(JSON.parse(String(init.body)) as Record<string, unknown>)
      return jsonResponse({
        ok: true,
        status: 'up-to-date',
        remoteDigest: 'sha256:registrydigest',
      })
    }
    if (url === '/api/password') {
      passwordCalls.push(JSON.parse(String(init.body)) as { currentPassword: string; newPassword: string })
      return jsonResponse({ authenticated: true })
    }
    if (url === '/api/logout') {
      logoutCalls += 1
      return jsonResponse(undefined, { status: 204 })
    }
    throw new Error(`unexpected request ${url}`)
  })
  return {
    fetchMock,
    saveCalls,
    testCalls,
    registryCalls,
    passwordCalls,
    logoutCalls: () => logoutCalls,
  }
}

async function openSettings() {
  renderApp('/settings')
  await screen.findByRole('heading', { name: 'Settings' })
}

describe('settings screen', () => {
  it('saves schedule changes and keeps masked secrets', async () => {
    const api = install()
    await openSettings()

    fireEvent.click(await screen.findByRole('switch', { name: 'Enable scheduler' }))
    fireEvent.change(screen.getByLabelText('Interval (hours)'), { target: { value: '12' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('Settings saved')).toBeInTheDocument()
    expect(api.saveCalls).toHaveLength(1)
    expect(api.saveCalls[0].schedule).toMatchObject({
      enabled: true,
      mode: 'interval',
      intervalHours: 12,
    })
    expect(api.saveCalls[0].notifications.webhook.secret).toBe(MASK)
    const putCall = api.fetchMock.mock.calls.find(
      ([url, init]) =>
        String(url) === '/api/settings' && (init as RequestInit).method === 'PUT',
    )
    expect(new Headers((putCall?.[1] as RequestInit).headers).get('X-DockUp-Request')).toBe('1')
  })

  it('validates schedule values before saving', async () => {
    const api = install()
    await openSettings()

    fireEvent.change(await screen.findByLabelText('Interval (hours)'), {
      target: { value: '0' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('Use a whole number from 1 to 168.')).toBeInTheDocument()
    expect(api.saveCalls).toHaveLength(0)
  })

  it('rejects a maintenance window with equal start and end', async () => {
    const api = install()
    await openSettings()

    fireEvent.change(await screen.findByLabelText('Window end'), {
      target: { value: '03:00' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('End must differ from start.')).toBeInTheDocument()
    expect(api.saveCalls).toHaveLength(0)
  })

  it('shows server field errors and stays on the affected tab', async () => {
    const api = install({ saveFields: { 'schedule.intervalHours': 'Server rejected this.' } })
    await openSettings()

    fireEvent.change(await screen.findByLabelText('Interval (hours)'), {
      target: { value: '12' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(await screen.findByText('Server rejected this.')).toBeInTheDocument()
    expect(api.saveCalls).toHaveLength(1)
    expect(screen.getByRole('tab', { name: 'Schedule' })).toHaveAttribute('aria-selected', 'true')
  })

  it('saves changed notification settings before sending a test', async () => {
    const api = install()
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Notifications' }))
    const telegram = screen.getByRole('region', { name: 'Telegram' })
    fireEvent.click(within(telegram).getByRole('switch', { name: 'Enable Telegram notifications' }))
    fireEvent.change(within(telegram).getByLabelText('Bot token'), {
      target: { value: '123456:secret-token' },
    })
    fireEvent.change(within(telegram).getByLabelText('Chat ID'), {
      target: { value: '-100123' },
    })
    fireEvent.click(within(telegram).getByRole('button', { name: 'Send test' }))

    expect(await screen.findByText('Test message sent')).toBeInTheDocument()
    expect(api.saveCalls[0].notifications.telegram).toMatchObject({
      enabled: true,
      token: '123456:secret-token',
      chatId: '-100123',
    })
    expect(api.testCalls).toEqual(['telegram'])
    expect(screen.getByLabelText('Bot token')).toHaveValue(MASK)
  })

  it('shows a test failure without losing settings', async () => {
    const api = install({ failTest: true })
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Notifications' }))
    const webhook = screen.getByRole('region', { name: 'Webhook' })
    fireEvent.click(within(webhook).getByRole('switch', { name: 'Enable webhook notifications' }))
    fireEvent.change(within(webhook).getByLabelText('Webhook URL'), {
      target: { value: 'https://example.com/hook' },
    })
    fireEvent.click(within(webhook).getByRole('button', { name: 'Send test' }))

    expect(await screen.findByText('Test message failed')).toBeInTheDocument()
    expect(api.saveCalls).toHaveLength(1)
    expect(screen.getByLabelText('Webhook URL')).toHaveValue('https://example.com/hook')
  })

  it('adds and tests a registry credential', async () => {
    const api = install()
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Registries' }))
    fireEvent.change(screen.getByLabelText('Registry host'), {
      target: { value: 'registry.example.com' },
    })
    fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'deploy' } })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'registry-pass' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add registry' }))

    expect(screen.getByText('registry.example.com')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Test image'), {
      target: { value: 'registry.example.com/team/app:latest' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Test' }))

    expect(await screen.findByText('Registry reachable')).toBeInTheDocument()
    expect(api.registryCalls[0]).toMatchObject({
      image: 'registry.example.com/team/app:latest',
      host: 'registry.example.com',
      username: 'deploy',
      password: 'registry-pass',
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByText('Settings saved')).toBeInTheDocument()
    expect(api.saveCalls[0].registries[0]).toMatchObject({
      host: 'registry.example.com',
      username: 'deploy',
    })
  })

  it('validates and changes the admin password', async () => {
    const api = install()
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Security' }))
    fireEvent.change(screen.getByLabelText('Current password'), {
      target: { value: 'current password' },
    })
    fireEvent.change(screen.getByLabelText('New password'), {
      target: { value: 'a new long password' },
    })
    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'different' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Change password' }))
    expect(await screen.findByText('Passwords do not match.')).toBeInTheDocument()
    expect(api.passwordCalls).toHaveLength(0)

    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'a new long password' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Change password' }))
    expect(await screen.findByText('Password changed')).toBeInTheDocument()
    expect(api.passwordCalls[0]).toEqual({
      currentPassword: 'current password',
      newPassword: 'a new long password',
    })
  })

  it('logs out every session from the security tab', async () => {
    const api = install()
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Security' }))
    fireEvent.click(screen.getByRole('button', { name: 'Log out everywhere' }))
    const dialog = screen.getByRole('dialog', { name: 'Log out all sessions?' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Log out everywhere' }))

    await waitFor(() => {
      expect(api.logoutCalls()).toBe(1)
    })
    expect(await screen.findByRole('heading', { name: 'Sign in to DockUp' })).toBeInTheDocument()
  })

  it('reports DSM availability and blocks a missing DSM command', async () => {
    install({ overview: { ...defaultOverview, dsmAvailable: false } })
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'Notifications' }))
    const dsm = screen.getByRole('region', { name: 'DSM notifications' })
    expect(
      within(dsm).getByText(/synodsmnotify was not found on this NAS/),
    ).toBeInTheDocument()
    expect(within(dsm).getByRole('switch', { name: 'Enable DSM notifications' })).toBeDisabled()
    expect(within(dsm).getByRole('button', { name: 'Send test' })).toBeDisabled()
  })

  it('links every tab to a panel and supports arrow-key navigation', async () => {
    install()
    await openSettings()

    const tabs = screen.getAllByRole('tab')
    expect(tabs).toHaveLength(5)
    for (const tab of tabs) {
      const panel = document.getElementById(tab.getAttribute('aria-controls') ?? '')
      expect(panel).not.toBeNull()
      expect(panel).toHaveAttribute('aria-labelledby', tab.id)
      if (tab.getAttribute('aria-selected') === 'true') {
        expect(panel).not.toHaveAttribute('hidden')
      } else {
        expect(panel).toHaveAttribute('hidden')
      }
    }

    fireEvent.keyDown(tabs[0], { key: 'ArrowRight' })
    expect(tabs[1]).toHaveAttribute('aria-selected', 'true')
    expect(document.getElementById('settings-panel-notifications')).not.toHaveAttribute('hidden')
  })

  it('shows runtime information on the about tab', async () => {
    install()
    await openSettings()

    fireEvent.click(screen.getByRole('tab', { name: 'About' }))
    const about = within(screen.getByRole('tabpanel', { name: 'About' }))
    expect(about.getByText('v0.1.0')).toBeInTheDocument()
    expect(about.getByText('28.0.0 · API 1.47')).toBeInTheDocument()
    expect(about.getByText('Europe/Moscow')).toBeInTheDocument()
    expect(about.getByText('/volume1/dockup/dockup.db')).toBeInTheDocument()
    expect(about.getByText('1h 1m')).toBeInTheDocument()
    expect(about.getByRole('link', { name: 'DockUp README on GitHub' })).toHaveAttribute(
      'href',
      'https://github.com/AMV007/docker_control/blob/master/README.md#install-on-synology',
    )
  })
})
