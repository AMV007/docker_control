import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'

import type { HistoryEntry } from '../api/types'
import { FakeEventSource, mockEventSource } from '../test/eventSource'
import { jsonResponse, mockFetch } from '../test/http'
import { HistoryScreen } from './History'

const TIMESTAMP = '2026-11-27T08:00:00Z'

function makeEntry(overrides: Partial<HistoryEntry> = {}): HistoryEntry {
  return {
    id: 1,
    container: 'web',
    project: 'stack',
    image: 'nginx:1.27',
    fromDigest: 'sha256:olddigest',
    toDigest: 'sha256:newdigest',
    fromImageId: 'sha256:oldimage',
    toImageId: 'sha256:newimage',
    status: 'success',
    trigger: 'manual',
    startedAt: TIMESTAMP,
    finishedAt: TIMESTAMP,
    durationMs: 4200,
    message: 'Container recreated',
    ...overrides,
  }
}

interface ServeOptions {
  failFirst?: boolean
}

function serveHistory(entries: HistoryEntry[], options: ServeOptions = {}) {
  const historyCalls: URL[] = []
  let failed = false
  mockFetch((url) => {
    if (url === '/api/containers') {
      const names = [...new Set(entries.map((entry) => entry.container))]
      return jsonResponse({ containers: names.map((name) => ({ name })) })
    }
    if (url.startsWith('/api/history?')) {
      if (options.failFirst && !failed) {
        failed = true
        return jsonResponse({ error: 'History store unavailable' }, { status: 503 })
      }
      const parsed = new URL(url, 'http://dockup.local')
      const container = parsed.searchParams.get('container') ?? ''
      const status = parsed.searchParams.get('status') ?? ''
      const limit = Number(parsed.searchParams.get('limit') ?? '20')
      const offset = Number(parsed.searchParams.get('offset') ?? '0')
      const filtered = entries.filter(
        (entry) =>
          (!container || entry.container === container) && (!status || entry.status === status),
      )
      historyCalls.push(parsed)
      return jsonResponse({
        entries: filtered.slice(offset, offset + limit),
        total: filtered.length,
        limit,
        offset,
      })
    }
    throw new Error(`unexpected request ${url}`)
  })
  return historyCalls
}

describe('history screen', () => {
  it('renders entries and opens entry details', async () => {
    serveHistory([makeEntry({ id: 7 })])
    render(<HistoryScreen />)

    expect(await screen.findByText('1–1 of 1')).toBeInTheDocument()
    expect(screen.getByText('nginx:1.27')).toBeInTheDocument()
    expect(within(screen.getByRole('table')).getByText('Success')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Open update 7 for web' }))

    const dialog = await screen.findByRole('dialog', { name: 'Update #7' })
    expect(within(dialog).getByText('Container recreated')).toBeInTheDocument()
    expect(within(dialog).getByText('sha256:olddigest')).toBeInTheDocument()
    expect(within(dialog).getByText('sha256:newimage')).toBeInTheDocument()
    expect(within(dialog).getByText('4s')).toBeInTheDocument()
  })

  it('filters by container and status', async () => {
    const entries = [
      makeEntry({ id: 1, container: 'web', status: 'success' }),
      makeEntry({ id: 2, container: 'db', status: 'failed', image: 'postgres:17' }),
      makeEntry({ id: 3, container: 'web', status: 'rolled_back' }),
    ]
    const calls = serveHistory(entries)
    render(<HistoryScreen />)

    expect(await screen.findByText('1–3 of 3')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Container'), { target: { value: 'db' } })
    await waitFor(() => {
      expect(calls.at(-1)?.searchParams.get('container')).toBe('db')
      expect(screen.getByText('1–1 of 1')).toBeInTheDocument()
    })

    fireEvent.change(screen.getByLabelText('Container'), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'failed' } })
    await waitFor(() => {
      expect(calls.at(-1)?.searchParams.get('status')).toBe('failed')
      expect(screen.getByText('1–1 of 1')).toBeInTheDocument()
    })
    expect(within(screen.getByRole('table')).getByText('Failed')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    await waitFor(() => {
      expect(screen.getByText('1–3 of 3')).toBeInTheDocument()
    })
  })

  it('pages through history', async () => {
    const entries = Array.from({ length: 25 }, (_, index) =>
      makeEntry({ id: index + 1, container: index % 2 === 0 ? 'web' : 'db' }),
    )
    const calls = serveHistory(entries)
    render(<HistoryScreen />)

    expect(await screen.findByText('1–20 of 25')).toBeInTheDocument()
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))

    await waitFor(() => {
      expect(calls.at(-1)?.searchParams.get('offset')).toBe('20')
      expect(screen.getByText('21–25 of 25')).toBeInTheDocument()
    })
    expect(screen.getByText('Page 2 of 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Previous' }))
    await waitFor(() => {
      expect(screen.getByText('1–20 of 25')).toBeInTheDocument()
    })
  })

  it('shows an empty state and retries after an error', async () => {
    serveHistory([], { failFirst: true })
    render(<HistoryScreen />)

    expect(await screen.findByText('History store unavailable')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByText('No updates yet')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'failed' } })
    expect(await screen.findByText('No matching history')).toBeInTheDocument()
  })

  it('reloads when a run finishes', async () => {
    const entries = [makeEntry()]
    const calls = serveHistory(entries)
    mockEventSource()
    render(<HistoryScreen />)

    await screen.findByText('1–1 of 1')
    expect(calls).toHaveLength(1)
    const source = FakeEventSource.instances[0]
    const run = {
      id: 'run-1',
      kind: 'update',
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
    }
    act(() => {
      source.emitRun(run)
      source.emitRun({ ...run, state: 'finished', finishedAt: TIMESTAMP })
    })

    await waitFor(() => {
      expect(calls.length).toBeGreaterThanOrEqual(2)
    })
  })
})
