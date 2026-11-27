import { useCallback, useEffect, useRef, useState } from 'react'

import { api, ApiError } from '../api/client'
import type { RunSnapshot } from '../api/types'

export type StreamConnection = 'connecting' | 'open' | 'error'

interface RunStreamCallbacks {
  onStarted?: (run: RunSnapshot) => void
  onFinished?: (run: RunSnapshot) => void
}

export function useRunStream(callbacks: RunStreamCallbacks = {}) {
  const [run, setRun] = useState<RunSnapshot | null>(null)
  const [connection, setConnection] = useState<StreamConnection>('connecting')
  const runRef = useRef<RunSnapshot | null>(null)
  const finishedRef = useRef<string | null>(null)
  const onStartedRef = useRef(callbacks.onStarted)
  const onFinishedRef = useRef(callbacks.onFinished)

  useEffect(() => {
    onStartedRef.current = callbacks.onStarted
    onFinishedRef.current = callbacks.onFinished
  }, [callbacks.onFinished, callbacks.onStarted])

  const apply = useCallback((next: RunSnapshot) => {
    const previous = runRef.current
    runRef.current = next
    setRun(next)
    if (
      next.state === 'running' &&
      (!previous || previous.id !== next.id || previous.state !== 'running')
    ) {
      onStartedRef.current?.(next)
    }
    if (next.state !== 'running' && previous?.id === next.id && previous.state === 'running') {
      finishedRef.current = next.id
      onFinishedRef.current?.(next)
    }
  }, [])

  const track = useCallback(
    (next: RunSnapshot) => {
      const current = runRef.current
      if (next.state === 'running' && current?.id === next.id && current.state !== 'running') {
        if (finishedRef.current !== current.id) {
          finishedRef.current = current.id
          onFinishedRef.current?.(current)
        }
        return
      }
      apply(next)
    },
    [apply],
  )

  useEffect(() => {
    if (typeof EventSource !== 'function') {
      return
    }
    let active = true
    const source = new EventSource('/api/events')

    const stillCurrent = (current: RunSnapshot) => {
      const latest = runRef.current
      return latest?.id === current.id && latest.state === 'running'
    }

    const refreshKnownRun = () => {
      const current = runRef.current
      if (!current || current.state !== 'running') {
        return
      }
      api
        .run(current.id)
        .then((next) => {
          if (active && stillCurrent(current)) {
            apply(next)
          }
        })
        .catch((cause: unknown) => {
          if (!active || !stillCurrent(current)) {
            return
          }
          if (!(cause instanceof ApiError) || cause.status !== 404) {
            return
          }
          apply({
            ...current,
            state: 'failed',
            finishedAt: new Date().toISOString(),
            error: 'Run state is no longer available after the service restarted.',
          })
        })
    }

    const onOpen = () => {
      if (active) {
        setConnection('open')
        refreshKnownRun()
      }
    }
    const onRun = (event: Event) => {
      if (!active) {
        return
      }
      try {
        apply(JSON.parse((event as MessageEvent<string>).data) as RunSnapshot)
      } catch {
        return
      }
    }
    const onError = () => {
      if (active) {
        setConnection('error')
      }
    }

    source.addEventListener('open', onOpen)
    source.addEventListener('run', onRun)
    source.onerror = onError

    return () => {
      active = false
      source.close()
    }
  }, [apply])

  return { run, connection, track }
}
