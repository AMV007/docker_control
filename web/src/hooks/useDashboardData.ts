import { useCallback, useEffect, useRef, useState } from 'react'

import { api } from '../api/client'
import type { Container, Overview } from '../api/types'

type DashboardStatus = 'loading' | 'ready' | 'error'

interface DashboardState {
  status: DashboardStatus
  overview: Overview | null
  containers: Container[]
  error: string | null
  refreshError: string | null
  overviewError: string | null
  refreshing: boolean
}

interface Loaded<T> {
  ok: true
  value: T
}

interface Failed {
  ok: false
  error: string
}

type Result<T> = Loaded<T> | Failed

function messageOf(cause: unknown, fallback: string): string {
  return cause instanceof Error ? cause.message : fallback
}

async function settle<T>(request: Promise<T>, fallback: string): Promise<Result<T>> {
  try {
    return { ok: true, value: await request }
  } catch (cause) {
    return { ok: false, error: messageOf(cause, fallback) }
  }
}

async function fetchDashboard(): Promise<{
  overview: Result<Overview>
  containers: Result<Container[]>
}> {
  const [overview, list] = await Promise.all([
    settle(api.overview(false), 'DockUp could not load summary data.'),
    settle(api.containers(), 'DockUp could not load the container list.'),
  ])
  if (!list.ok) {
    return { overview, containers: list }
  }
  return {
    overview,
    containers: {
      ok: true,
      value: (list.value.containers ?? []).map((container) => ({
        ...container,
        check: container.check ?? { status: 'unknown' },
      })),
    },
  }
}

export function useDashboardData() {
  const [state, setState] = useState<DashboardState>({
    status: 'loading',
    overview: null,
    containers: [],
    error: null,
    refreshError: null,
    overviewError: null,
    refreshing: false,
  })
  const requestSequence = useRef(0)
  const firstLoad = useRef(true)

  const reload = useCallback(async (initial = false) => {
    const requestID = ++requestSequence.current
    const showLoading = initial && !firstLoad.current
    firstLoad.current = false
    if (!initial || showLoading) {
      setState((current) => ({
        ...current,
        status: showLoading ? 'loading' : current.status,
        error: showLoading ? null : current.error,
        overviewError: showLoading ? null : current.overviewError,
        refreshing: !initial,
      }))
    }

    const result = await fetchDashboard()
    if (requestID !== requestSequence.current) {
      return
    }

    setState((current) => {
      const overview = result.overview.ok
        ? result.overview.value
        : initial
          ? null
          : current.overview
      const overviewError = result.overview.ok ? null : result.overview.error

      if (!result.containers.ok) {
        if (initial || current.status !== 'ready') {
          return {
            ...current,
            status: 'error',
            overview,
            error: result.containers.error,
            refreshError: null,
            overviewError,
            refreshing: false,
          }
        }
        return {
          ...current,
          overview,
          refreshError: result.containers.error,
          overviewError,
          refreshing: false,
        }
      }

      return {
        status: 'ready',
        overview,
        containers: result.containers.value,
        error: null,
        refreshError: null,
        overviewError,
        refreshing: false,
      }
    })
  }, [])

  useEffect(() => {
    void reload(true)
  }, [reload])

  const updateContainer = useCallback((name: string, change: Partial<Container>) => {
    setState((current) => ({
      ...current,
      containers: current.containers.map((container) =>
        container.name === name ? { ...container, ...change } : container,
      ),
    }))
  }, [])

  return { ...state, reload, updateContainer }
}
