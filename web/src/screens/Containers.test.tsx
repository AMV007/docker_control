import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'

import { ToastProvider } from '../app/ToastProvider'
import type { Container, Overview, RunSnapshot } from '../api/types'
import { FakeEventSource, mockEventSource } from '../test/eventSource'
import { jsonResponse, mockFetch } from '../test/http'
import { ContainersScreen } from './Containers'

const TIMESTAMP = '2026-11-27T08:00:00Z'

function makeContainer(overrides: Partial<Container> = {}): Container {
  return {
    id: 'id-web',
    name: 'web',
    image: 'nginx:latest',
    tag: 'latest',
    imageId: 'sha256:web',
    state: 'running',
    health: 'healthy',
    project: 'stack',
    service: 'web',
    created: TIMESTAMP,
    autoUpdate: true,
    policySource: 'ui',
    check: { status: 'available', checkedAt: TIMESTAMP },
    labels: {},
    ...overrides,
  }
}

function makeOverview(containers: Container[]): Overview {
  const summary = {
    checked: containers.length,
    updated: 1,
    upToDate: containers.length - 1,
    rolledBack: 0,
    failed: 0,
    skipped: 0,
  }
  return {
    version: '0.1.0',
    demo: false,
    timeZone: 'Local',
    now: TIMESTAMP,
    uptimeSeconds: 3600,
    docker: { connected: true, version: '28.0.0' },
    counts: {
      total: containers.length,
      enabled: containers.filter((container) => container.autoUpdate).length,
      updatesAvailable: containers.filter((container) => container.check.status === 'available')
        .length,
      problems: containers.filter((container) => container.check.status === 'check-failed').length,
    },
    schedule: {
      enabled: true,
      mode: 'daily',
      nextRunAt: '2026-11-28T03:00:00Z',
      lastRunAt: TIMESTAMP,
      lastResult: 'success',
      lastSummary: summary,
    },
    lastRun: {
      at: TIMESTAMP,
      kind: 'check-update',
      trigger: 'schedule',
      result: 'success',
      summary,
    },
    notifications: {},
    dsmAvailable: false,
  }
}

function makeRun(overrides: Partial<RunSnapshot> = {}): RunSnapshot {
  return {
    id: 'run-1',
    kind: 'check-update',
    trigger: 'manual',
    state: 'running',
    startedAt: TIMESTAMP,
    steps: [],
    summary: {
      checked: 0,
      updated: 0,
      upToDate: 0,
      rolledBack: 0,
      failed: 0,
      skipped: 0,
    },
    ...overrides,
  }
}

function renderDashboard() {
  return render(
    <ToastProvider>
      <ContainersScreen />
    </ToastProvider>,
  )
}

function installDashboard(
  containers: Container[],
  overview = makeOverview(containers),
  extra?: (url: string, init: RequestInit) => Response | Promise<Response>,
) {
  return mockFetch((url, init) => {
    if (url.startsWith('/api/overview')) {
      return jsonResponse(overview)
    }
    if (url === '/api/containers') {
      return jsonResponse({ containers })
    }
    if (extra) {
      return extra(url, init)
    }
    throw new Error(`unexpected request ${url}`)
  })
}

describe('containers dashboard', () => {
  it('loads the summary, groups containers and displays update status', async () => {
    installDashboard([
      makeContainer(),
      makeContainer({
        id: 'id-db',
        name: 'db',
        image: 'postgres:17',
        project: undefined,
        service: undefined,
        autoUpdate: false,
        check: { status: 'unknown' },
      }),
    ])
    mockEventSource()

    renderDashboard()

    expect(await screen.findByText('web')).toBeInTheDocument()
    expect(screen.getByText('db')).toBeInTheDocument()
    expect(screen.getByText('Update available')).toBeInTheDocument()
    expect(screen.getByText('Not checked')).toBeInTheDocument()
    expect(screen.getByText('stack')).toBeInTheDocument()
    expect(screen.getByText('Standalone')).toBeInTheDocument()
    expect(screen.getByText('Auto-update on')).toBeInTheDocument()
    expect(screen.getByText('Updates available')).toBeInTheDocument()
  })

  it('searches and filters the container list', async () => {
    installDashboard([
      makeContainer(),
      makeContainer({
        id: 'id-db',
        name: 'db',
        image: 'postgres:17',
        autoUpdate: false,
        check: { status: 'up-to-date', checkedAt: TIMESTAMP },
      }),
    ])
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')

    const search = screen.getByLabelText('Search containers')
    fireEvent.change(search, { target: { value: 'postgres' } })
    expect(screen.queryByText('web')).not.toBeInTheDocument()
    expect(screen.getByText('db')).toBeInTheDocument()

    fireEvent.change(search, { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: /Updates/ }))
    expect(screen.getByText('web')).toBeInTheDocument()
    expect(screen.queryByText('db')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /All/ }))
    fireEvent.change(search, { target: { value: 'missing' } })
    expect(screen.getByRole('heading', { name: 'No matching containers' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(screen.getByText('web')).toBeInTheDocument()
  })

  it('optimistically enables an update policy and keeps the server result', async () => {
    const fetchMock = installDashboard([
      makeContainer({ autoUpdate: false, policySource: 'default' }),
    ])
    mockEventSource()

    renderDashboard()
    const toggle = await screen.findByRole('switch', { name: 'Auto-update for web' })
    expect(toggle).not.toBeChecked()

    fetchMock.mockImplementation((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url === '/api/containers/web' && init?.method === 'PATCH') {
        return Promise.resolve(
          jsonResponse({ autoUpdate: true, source: 'ui', updatedAt: TIMESTAMP }),
        )
      }
      if (url.startsWith('/api/overview'))
        return Promise.resolve(jsonResponse(makeOverview([makeContainer()])))
      if (url === '/api/containers')
        return Promise.resolve(jsonResponse({ containers: [makeContainer()] }))
      return Promise.reject(new Error(`unexpected request ${url}`))
    })

    fireEvent.click(toggle)
    expect(toggle).toBeChecked()
    expect(await screen.findByText('Auto-update enabled')).toBeInTheDocument()

    const patchCall = fetchMock.mock.calls.find(
      ([url, init]) => String(url) === '/api/containers/web' && init?.method === 'PATCH',
    )
    expect(patchCall).toBeDefined()
    expect(JSON.parse(String(patchCall?.[1]?.body))).toEqual({ autoUpdate: true })
  })

  it('rolls back an optimistic policy change and shows the error', async () => {
    const container = makeContainer({ autoUpdate: false, policySource: 'default' })
    const fetchMock = installDashboard([container])
    mockEventSource()

    renderDashboard()
    const toggle = await screen.findByRole('switch', { name: 'Auto-update for web' })

    fetchMock.mockImplementation((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url === '/api/containers/web' && init?.method === 'PATCH') {
        return Promise.resolve(
          jsonResponse({ error: 'policy store failed', code: 'internal_error' }, { status: 500 }),
        )
      }
      return Promise.resolve(jsonResponse({ containers: [container] }))
    })

    fireEvent.click(toggle)
    expect(toggle).toBeChecked()
    expect(await screen.findByText('policy store failed')).toBeInTheDocument()
    expect(toggle).not.toBeChecked()
  })

  it('shows an error state when containers cannot be loaded', async () => {
    mockFetch((url) => {
      if (url.startsWith('/api/overview')) {
        return jsonResponse(makeOverview([]))
      }
      if (url === '/api/containers') {
        return jsonResponse({ error: 'Docker is unavailable' }, { status: 503 })
      }
      throw new Error(`unexpected request ${url}`)
    })
    mockEventSource()

    renderDashboard()

    expect(
      await screen.findByRole('heading', { name: 'Cannot load containers' }),
    ).toBeInTheDocument()
    expect(screen.getByText('Docker is unavailable')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument()
  })

  it('starts a run from the confirmation dialog and opens live progress', async () => {
    const container = makeContainer()
    const fetchMock = installDashboard([container])
    mockEventSource()

    fetchMock.mockImplementation((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.startsWith('/api/overview')) return Promise.resolve(jsonResponse(makeOverview([container])))
      if (url === '/api/containers')
        return Promise.resolve(jsonResponse({ containers: [container] }))
      if (url === '/api/run-now' && init?.method === 'POST') {
        return Promise.resolve(jsonResponse(makeRun({ id: 'run-now' }), { status: 202 }))
      }
      return Promise.reject(new Error(`unexpected request ${url}`))
    })

    renderDashboard()
    fireEvent.click(await screen.findByRole('button', { name: 'Run now' }))
    const dialog = screen.getByRole('dialog', { name: 'Run checks and updates?' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Run now' }))

    expect(await screen.findByText('Live progress')).toBeInTheDocument()
    expect(screen.getByText('Preparing the run')).toBeInTheDocument()
    expect(screen.getByText('Connecting to live updates…')).toBeInTheDocument()
    const close = screen.getByRole('button', { name: 'Close' })
    expect(close).toBeDisabled()
    expect(
      fetchMock.mock.calls.some(
        ([url, init]) => String(url) === '/api/run-now' && init?.method === 'POST',
      ),
    ).toBe(true)
  })

  it('tracks an active run from SSE and reloads after it finishes', async () => {
    const container = makeContainer()
    const fetchMock = installDashboard([container])
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')
    const source = FakeEventSource.instances[0]

    const running = makeRun({
      steps: [{ time: TIMESTAMP, container: 'web', step: 'pull', status: 'started' }],
    })
    act(() => {
      source.emitOpen()
      source.emitRun(running)
    })

    expect(await screen.findByText('Live progress')).toBeInTheDocument()
    expect(screen.getByText('web · Pulling image')).toBeInTheDocument()
    expect(screen.getByText('Progress updates live')).toBeInTheDocument()

    act(() => {
      source.emitError()
    })
    expect(screen.getByText('Live updates reconnecting…')).toBeInTheDocument()

    const finished = {
      ...running,
      state: 'finished' as const,
      finishedAt: TIMESTAMP,
      steps: [
        ...running.steps,
        { time: TIMESTAMP, container: 'web', step: 'cleanup', status: 'done' },
      ],
      summary: { ...running.summary, checked: 1, updated: 1 },
    }
    act(() => {
      source.emitRun(finished)
    })

    const drawer = screen.getByLabelText('Run progress')
    expect(await within(drawer).findByText('1 checked · 1 updated')).toBeInTheDocument()
    const close = screen.getByRole('button', { name: 'Close' })
    expect(close).toBeEnabled()
    fireEvent.click(close)
    expect(screen.queryByText('Live progress')).not.toBeInTheDocument()

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.filter(([url]) => String(url) === '/api/containers'),
      ).toHaveLength(2)
    })
  })

  it('recovers when the known run disappears after a service restart', async () => {
    const container = makeContainer()
    installDashboard([container], undefined, (url) => {
      if (url === '/api/runs/run-1') {
        return jsonResponse({ error: 'run not found', code: 'not_found' }, { status: 404 })
      }
      throw new Error(`unexpected request ${url}`)
    })
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')
    const source = FakeEventSource.instances[0]
    act(() => {
      source.emitRun(makeRun())
      source.emitOpen()
    })

    expect(
      await screen.findByText('Run state is no longer available after the service restarted.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Close' })).toBeEnabled()
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Check now' })).toBeEnabled()
      expect(screen.getByRole('button', { name: 'Run now' })).toBeEnabled()
    })
  })

  it('formats the next run in the NAS timezone', async () => {
    const container = makeContainer()
    const overview = makeOverview([container])
    overview.timeZone = 'Europe/Moscow'
    overview.schedule.nextRunAt = '2026-11-28T00:00:00Z'
    installDashboard([container], overview)
    mockEventSource()

    renderDashboard()

    expect(
      await screen.findByText('Next run Sat, Nov 28, 03:00 (Europe/Moscow)'),
    ).toBeInTheDocument()
  })

  it('shows local-image errors and the failed-check timestamp', async () => {
    const checkedAt = new Date(Date.now() - 60_000).toISOString()
    installDashboard([
      makeContainer({
        health: 'none',
        check: {
          status: 'local',
          error: 'image nginx:latest was not found in registry',
          checkedAt,
        },
      }),
      makeContainer({
        id: 'id-broken',
        name: 'broken',
        check: {
          status: 'check-failed',
          error: 'registry unavailable',
          checkedAt,
        },
      }),
    ])
    mockEventSource()

    renderDashboard()

    expect(await screen.findByText('image nginx:latest was not found in registry')).toBeVisible()
    expect(screen.getByText('Local image')).toBeInTheDocument()
    expect(screen.getByText('registry unavailable')).toBeVisible()
    expect(screen.getAllByText(/^Checked /)).toHaveLength(2)
    expect(screen.getByRole('button', { name: 'Retry check broken' })).toHaveTextContent('Retry')
    expect(screen.queryByText(/Health: none/)).not.toBeInTheDocument()
  })

  it('keeps a manual last run after a page reload', async () => {
    const container = makeContainer()
    const overview = makeOverview([container])
    overview.counts.problems = 1
    overview.lastRun = {
      at: TIMESTAMP,
      kind: 'update',
      trigger: 'manual',
      result: 'completed-with-errors',
      summary: {
        checked: 2,
        updated: 1,
        upToDate: 0,
        rolledBack: 0,
        failed: 1,
        skipped: 0,
      },
      problems: ['web'],
    }
    installDashboard([container], overview)
    mockEventSource()

    renderDashboard()

    expect(await screen.findByText(/Manual · 2 checked · 1 updated · 1 failed/)).toBeVisible()
    expect(screen.getByText('Completed with errors')).toBeInTheDocument()
  })

  it('keeps the container list when overview fails', async () => {
    mockFetch((url) => {
      if (url.startsWith('/api/overview')) {
        return jsonResponse({ error: 'Overview is unavailable' }, { status: 503 })
      }
      if (url === '/api/containers') {
        return jsonResponse({ containers: [makeContainer()] })
      }
      throw new Error(`unexpected request ${url}`)
    })
    mockEventSource()

    renderDashboard()

    expect(await screen.findByText('web')).toBeInTheDocument()
    expect(screen.getByText('Summary and schedule data are unavailable.')).toBeInTheDocument()
    expect(screen.getByText('Overview is unavailable')).toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Cannot load containers' }),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Check now' })).toBeEnabled()
  })

  it('opens fresh container details from a row', async () => {
    const container = makeContainer()
    installDashboard([container], undefined, (url) => {
      if (url === '/api/containers/web') {
        return jsonResponse({
          container: {
            ...container,
            restartPolicy: 'unless-stopped',
            ports: [{ containerPort: 80, hostPort: 8080, protocol: 'tcp' }],
            mounts: [],
            labels: { owner: 'ops' },
          },
          history: [],
        })
      }
      throw new Error(`unexpected request ${url}`)
    })
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')
    fireEvent.click(screen.getByRole('button', { name: 'Open details for web' }))

    expect(await screen.findByRole('dialog', { name: 'web' })).toBeInTheDocument()
    expect(screen.getByText('unless-stopped')).toBeInTheDocument()
    expect(screen.getByText('8080 → 80/tcp')).toBeInTheDocument()
    expect(screen.getByText('No updates yet.')).toBeInTheDocument()
  })

  it('confirms a manual update for a container without a known newer image', async () => {
    const container = makeContainer({
      check: { status: 'up-to-date', checkedAt: TIMESTAMP },
    })
    const fetchMock = installDashboard([container], undefined, (url, init) => {
      if (url === '/api/containers/web/update' && init.method === 'POST') {
        return jsonResponse(makeRun({ kind: 'update', id: 'run-update' }), { status: 202 })
      }
      throw new Error(`unexpected request ${url}`)
    })
    mockEventSource()

    renderDashboard()
    fireEvent.click(await screen.findByRole('button', { name: 'Update web' }))
    const dialog = screen.getByRole('dialog', { name: 'Update web?' })
    expect(within(dialog).getByText(/No newer image is known right now/)).toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Update container' }))

    expect(await screen.findByText('Live progress')).toBeInTheDocument()
    expect(
      fetchMock.mock.calls.some(
        ([url, init]) => String(url) === '/api/containers/web/update' && init?.method === 'POST',
      ),
    ).toBe(true)
  })

  it('disables run confirmation while another run is active and still allows dismissal', async () => {
    const container = makeContainer()
    installDashboard([container])
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')
    fireEvent.click(screen.getByRole('button', { name: 'Run now' }))

    const dialog = screen.getByRole('dialog', { name: 'Run checks and updates?' })
    const source = FakeEventSource.instances[0]
    act(() => {
      source.emitOpen()
      source.emitRun(makeRun())
    })

    expect(within(dialog).getByRole('button', { name: 'Run now' })).toBeDisabled()
    expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeEnabled()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(
      screen.queryByRole('dialog', { name: 'Run checks and updates?' }),
    ).not.toBeInTheDocument()
  })

  it('shows a warning when the enabled schedule has no next run', async () => {
    const overview = makeOverview([])
    overview.schedule.nextRunAt = undefined
    installDashboard([], overview)
    mockEventSource()

    renderDashboard()

    expect(await screen.findByText('Next run not scheduled')).toBeInTheDocument()
  })

  it('shows the disabled reason for unsafe containers', async () => {
    installDashboard([
      makeContainer({ autoUpdate: false, unsafeReason: 'Container uses auto-remove.' }),
    ])
    mockEventSource()

    renderDashboard()
    expect(await screen.findByRole('switch', { name: 'Auto-update for web' })).toBeDisabled()
    expect(screen.getByText('Container uses auto-remove.')).toBeInTheDocument()
  })
  it('keeps the problems card and filter in sync with last-run problems', async () => {
    const container = makeContainer({ check: { status: 'up-to-date', checkedAt: TIMESTAMP } })
    const overview = makeOverview([container])
    overview.lastRun = {
      at: TIMESTAMP,
      kind: 'update',
      trigger: 'manual',
      result: 'completed-with-errors',
      summary: {
        checked: 1,
        updated: 0,
        upToDate: 0,
        rolledBack: 0,
        failed: 1,
        skipped: 0,
      },
      problems: ['web'],
    }
    installDashboard([container], overview)
    mockEventSource()

    renderDashboard()
    await screen.findByText('web')
    fireEvent.click(screen.getByRole('button', { name: /Problems/ }))

    expect(screen.getByText('web')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Problems/ })).toHaveTextContent('1')
    const problemsCard = screen.getByText('Problems', { selector: '.du-stat__label' }).closest('.du-stat')
    expect(problemsCard).not.toBeNull()
    expect(within(problemsCard as HTMLElement).getByText('1')).toBeInTheDocument()
  })

})
