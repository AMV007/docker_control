import { useCallback, useEffect, useState } from 'react'

import { api } from '../api/client'
import type { Container, Overview } from '../api/types'

type DashboardStatus = 'loading' | 'ready' | 'error'

interface DashboardState {
  status: DashboardStatus
  overview: Overview | null
  containers: Container[]
  error: string | null
  refreshError: string | null
  refreshing: boolean
}

interface DashboardPayload {
  overview: Overview
  containers: Container[]
}

async function fetchDashboard(): Promise<DashboardPayload> {
  const [overview, list] = await Promise.all([api.overview(), api.containers()])
  return {
    overview,
    containers: (list.containers ?? []).map((container) => ({
      ...container,
      check: container.check ?? { status: 'unknown' },
    })),
  }
}

function messageOf(cause: unknown): string {
  return cause instanceof Error ? cause.message : 'DockUp could not load the container list.'
}

export function useDashboardData() {
  const [state, setState] = useState<DashboardState>({
    status: 'loading',
    overview: null,
    containers: [],
    error: null,
    refreshError: null,
    refreshing: false,
  })

  useEffect(() => {
    let active = true
    fetchDashboard()
      .then((payload) => {
        if (active) {
          setState({
            status: 'ready',
            ...payload,
            error: null,
            refreshError: null,
            refreshing: false,
          })
        }
      })
      .catch((cause: unknown) => {
        if (active) {
          setState((current) => ({
            ...current,
            status: 'error',
            error: messageOf(cause),
            refreshing: false,
          }))
        }
      })
    return () => {
      active = false
    }
  }, [])

  const reload = useCallback(async (initial = false) => {
    setState((current) => ({
      ...current,
      status: initial ? 'loading' : current.status,
      error: initial ? null : current.error,
      refreshing: !initial,
    }))
    try {
      const payload = await fetchDashboard()
      setState({
        status: 'ready',
        ...payload,
        error: null,
        refreshError: null,
        refreshing: false,
      })
    } catch (cause) {
      setState((current) => ({
        ...current,
        status: current.status === 'ready' ? current.status : 'error',
        error: current.status === 'ready' ? current.error : messageOf(cause),
        refreshError: current.status === 'ready' ? messageOf(cause) : null,
        refreshing: false,
      }))
    }
  }, [])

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
