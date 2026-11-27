import { act, renderHook, waitFor } from '@testing-library/react'
import { vi } from 'vitest'

import type { Container, Overview } from '../api/types'
import { jsonResponse } from '../test/http'
import { useDashboardData } from './useDashboardData'

const TIMESTAMP = '2026-11-27T08:00:00Z'

function makeOverview(version: string): Overview {
  return {
    version,
    demo: false,
    timeZone: 'UTC',
    now: TIMESTAMP,
    uptimeSeconds: 1,
    docker: { connected: true },
    counts: { total: 1, enabled: 1, updatesAvailable: 0, problems: 0 },
    schedule: { enabled: true },
    notifications: {},
    dsmAvailable: false,
  }
}

function makeContainer(name: string): Container {
  return {
    id: name,
    name,
    image: 'nginx:latest',
    tag: 'latest',
    imageId: 'sha256:test',
    state: 'running',
    health: 'healthy',
    created: TIMESTAMP,
    autoUpdate: true,
    check: { status: 'up-to-date', checkedAt: TIMESTAMP },
  }
}

interface Deferred<T> {
  promise: Promise<T>
  resolve: (value: T) => void
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

describe('useDashboardData', () => {
  it('applies only the newest overlapping reload', async () => {
    let initial = true
    const overviewPending: Deferred<Response>[] = []
    const containerPending: Deferred<Response>[] = []
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input)
      if (initial && url.startsWith('/api/overview')) {
        return Promise.resolve(jsonResponse(makeOverview('initial')))
      }
      if (initial && url === '/api/containers') {
        return Promise.resolve(jsonResponse({ containers: [makeContainer('initial')] }))
      }
      if (url.startsWith('/api/overview')) {
        const pending = deferred<Response>()
        overviewPending.push(pending)
        return pending.promise
      }
      if (url === '/api/containers') {
        const pending = deferred<Response>()
        containerPending.push(pending)
        return pending.promise
      }
      return Promise.reject(new Error(`unexpected request ${url}`))
    })
    vi.stubGlobal('fetch', fetchMock)

    const { result } = renderHook(() => useDashboardData())
    await waitFor(() => {
      expect(result.current.status).toBe('ready')
      expect(result.current.containers[0]?.name).toBe('initial')
    })

    initial = false
    act(() => {
      void result.current.reload()
      void result.current.reload()
    })
    await waitFor(() => {
      expect(overviewPending).toHaveLength(2)
      expect(containerPending).toHaveLength(2)
    })

    await act(async () => {
      overviewPending[1].resolve(jsonResponse(makeOverview('second')))
      containerPending[1].resolve(jsonResponse({ containers: [makeContainer('second')] }))
    })
    await waitFor(() => {
      expect(result.current.containers[0]?.name).toBe('second')
      expect(result.current.refreshing).toBe(false)
    })

    await act(async () => {
      overviewPending[0].resolve(jsonResponse(makeOverview('first')))
      containerPending[0].resolve(jsonResponse({ containers: [makeContainer('first')] }))
      await Promise.resolve()
    })
    expect(result.current.containers[0]?.name).toBe('second')
    expect(result.current.overview?.version).toBe('second')
  })
})
