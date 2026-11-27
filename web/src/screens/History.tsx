import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'

import { api } from '../api/client'
import type {
  Container,
  HistoryEntry,
  HistoryResponse,
  HistoryStatus,
} from '../api/types'
import { Badge } from '../components/Badge'
import { Button } from '../components/Button'
import { Dialog } from '../components/Dialog'
import { Spinner } from '../components/Spinner'
import { useRunStream } from '../hooks/useRunStream'
import { historyStatusDisplay, triggerLabel } from '../lib/containerDisplay'
import {
  absoluteTime,
  formatDuration,
  relativeTime,
  shortDigest,
} from '../lib/format'

const PAGE_SIZE = 20

type StatusFilter = HistoryStatus | ''

interface HistoryState {
  status: 'loading' | 'ready' | 'error'
  entries: HistoryEntry[]
  total: number
  error: string | null
}

const STATUS_OPTIONS: { value: StatusFilter; label: string }[] = [
  { value: '', label: 'All statuses' },
  { value: 'success', label: 'Success' },
  { value: 'failed', label: 'Failed' },
  { value: 'rolled_back', label: 'Rolled back' },
  { value: 'skipped', label: 'Skipped' },
]

function errorMessage(cause: unknown): string {
  return cause instanceof Error ? cause.message : 'DockUp could not load update history.'
}

function InfoRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="du-details__row">
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

function EntryDetails({ entry, onClose }: { entry: HistoryEntry; onClose: () => void }) {
  const status = historyStatusDisplay(entry.status)
  return (
    <Dialog
      open
      title={`Update #${entry.id}`}
      onClose={onClose}
      footer={
        <Button type="button" variant="secondary" onClick={onClose}>
          Close
        </Button>
      }
    >
      <div className="du-history-detail">
        <div className="du-history-detail__lead">
          <div>
            <p className="du-history-detail__container">{entry.container}</p>
            <p className="du-history-detail__image">{entry.image}</p>
          </div>
          <Badge tone={status.tone}>{status.label}</Badge>
        </div>
        {entry.message ? <p className="du-history-detail__message">{entry.message}</p> : null}
        <dl className="du-details__grid">
          <InfoRow label="Project">{entry.project || '—'}</InfoRow>
          <InfoRow label="Trigger">{triggerLabel(entry.trigger)}</InfoRow>
          <InfoRow label="Started">{absoluteTime(entry.startedAt) ?? '—'}</InfoRow>
          <InfoRow label="Finished">{absoluteTime(entry.finishedAt) ?? '—'}</InfoRow>
          <InfoRow label="Duration">{formatDuration(entry.durationMs)}</InfoRow>
          <InfoRow label="From digest">
            <code className="du-details__code">{entry.fromDigest || '—'}</code>
          </InfoRow>
          <InfoRow label="To digest">
            <code className="du-details__code">{entry.toDigest || '—'}</code>
          </InfoRow>
          <InfoRow label="From image ID">
            <code className="du-details__code">{entry.fromImageId || '—'}</code>
          </InfoRow>
          <InfoRow label="To image ID">
            <code className="du-details__code">{entry.toImageId || '—'}</code>
          </InfoRow>
          {entry.runId ? (
            <InfoRow label="Run ID">
              <code className="du-details__code">{entry.runId}</code>
            </InfoRow>
          ) : null}
        </dl>
      </div>
    </Dialog>
  )
}

export function HistoryScreen() {
  const [containerFilter, setContainerFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('')
  const [offset, setOffset] = useState(0)
  const [attempt, setAttempt] = useState(0)
  const [selected, setSelected] = useState<HistoryEntry | null>(null)
  const [containers, setContainers] = useState<Container[]>([])
  const [state, setState] = useState<HistoryState>({
    status: 'loading',
    entries: [],
    total: 0,
    error: null,
  })
  const requestSequence = useRef(0)

  const refresh = useCallback(() => {
    setAttempt((value) => value + 1)
  }, [])
  useRunStream({ onFinished: refresh })

  useEffect(() => {
    let active = true
    const requestID = ++requestSequence.current
    api
      .history({
        container: containerFilter || undefined,
        status: statusFilter || undefined,
        limit: PAGE_SIZE,
        offset,
      })
      .then((result: HistoryResponse) => {
        if (active && requestID === requestSequence.current) {
          setState({
            status: 'ready',
            entries: result.entries,
            total: result.total,
            error: null,
          })
        }
      })
      .catch((cause: unknown) => {
        if (active && requestID === requestSequence.current) {
          setState({
            status: 'error',
            entries: [],
            total: 0,
            error: errorMessage(cause),
          })
        }
      })
    return () => {
      active = false
    }
  }, [containerFilter, statusFilter, offset, attempt])

  useEffect(() => {
    let active = true
    api
      .containers()
      .then((result) => {
        if (active) {
          setContainers(result.containers ?? [])
        }
      })
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [])

  const containerOptions = useMemo(() => {
    const names = new Set([
      ...containers.map((container) => container.name),
      ...state.entries.map((entry) => entry.container),
    ])
    if (containerFilter) {
      names.add(containerFilter)
    }
    return [...names].sort((left, right) => left.localeCompare(right))
  }, [containerFilter, containers, state.entries])

  const filtersActive = Boolean(containerFilter || statusFilter)
  const page = Math.floor(offset / PAGE_SIZE) + 1
  const pageCount = Math.max(1, Math.ceil(state.total / PAGE_SIZE))
  const first = state.total > 0 ? offset + 1 : 0
  const last = Math.min(offset + state.entries.length, state.total)

  const loadFirstPage = () => {
    setOffset(0)
    setState((current) => ({ ...current, status: 'loading', error: null }))
  }

  const changeContainer = (value: string) => {
    setContainerFilter(value)
    loadFirstPage()
  }

  const changeStatus = (value: StatusFilter) => {
    setStatusFilter(value)
    loadFirstPage()
  }

  const clearFilters = () => {
    setContainerFilter('')
    setStatusFilter('')
    loadFirstPage()
  }

  const retry = () => {
    setState((current) => ({ ...current, status: 'loading', error: null }))
    setAttempt((value) => value + 1)
  }

  const previousPage = () => {
    setState((current) => ({ ...current, status: 'loading', error: null }))
    setOffset((value) => Math.max(0, value - PAGE_SIZE))
  }

  const nextPage = () => {
    setState((current) => ({ ...current, status: 'loading', error: null }))
    setOffset((value) => value + PAGE_SIZE)
  }

  const openEntry = (entry: HistoryEntry) => {
    setSelected(entry)
  }

  return (
    <div className="du-page">
      <header className="du-page__header">
        <div>
          <p className="du-eyebrow">Update log</p>
          <h1 className="du-page__title">History</h1>
          <p className="du-page__subtitle">
            Every update attempt with image digests, status and timing.
          </p>
        </div>
      </header>

      <div className="du-history-toolbar">
        <label className="du-history-filter">
          <span>Container</span>
          <select
            className="du-field__input"
            value={containerFilter}
            onChange={(event) => changeContainer(event.target.value)}
          >
            <option value="">All containers</option>
            {containerOptions.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <label className="du-history-filter">
          <span>Status</span>
          <select
            className="du-field__input"
            value={statusFilter}
            onChange={(event) => changeStatus(event.target.value as StatusFilter)}
          >
            {STATUS_OPTIONS.map((option) => (
              <option key={option.value || 'all'} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
        {filtersActive ? (
          <Button type="button" variant="secondary" onClick={clearFilters}>
            Clear filters
          </Button>
        ) : null}
        <Button type="button" variant="secondary" onClick={refresh}>
          Refresh
        </Button>
      </div>

      {state.status === 'loading' ? (
        <div className="du-history-loading" role="status" aria-label="Loading history">
          <Spinner />
          <span>Loading update history…</span>
        </div>
      ) : null}

      {state.status === 'error' ? (
        <section className="du-error-state" role="alert">
          <h2>Cannot load history</h2>
          <p>{state.error}</p>
          <Button type="button" onClick={retry}>
            Try again
          </Button>
        </section>
      ) : null}

      {state.status === 'ready' && state.entries.length === 0 ? (
        <section className="du-empty" aria-labelledby="history-empty-title">
          <span className="du-empty__icon" aria-hidden="true">
            <svg viewBox="0 0 48 48">
              <circle cx="24" cy="24" r="13" fill="none" stroke="currentColor" strokeWidth="3" />
              <path
                d="M24 17v8l6 3"
                fill="none"
                stroke="currentColor"
                strokeWidth="3"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </span>
          <h2 id="history-empty-title">
            {filtersActive ? 'No matching history' : 'No updates yet'}
          </h2>
          {filtersActive ? (
            <>
              <p>Try another container or status filter.</p>
              <Button type="button" variant="secondary" onClick={clearFilters}>
                Clear filters
              </Button>
            </>
          ) : (
            <p>
              Update attempts will appear here after DockUp checks or updates a container. Enable
              auto-update or run an update from the Containers screen.
            </p>
          )}
        </section>
      ) : null}

      {state.status === 'ready' && state.entries.length > 0 ? (
        <>
          <div className="du-table-wrap">
            <table className="du-table du-history-table">
              <caption className="du-sr-only">Container update history</caption>
              <thead>
                <tr>
                  <th scope="col">Time</th>
                  <th scope="col">Container</th>
                  <th scope="col">Change</th>
                  <th scope="col">Status</th>
                  <th scope="col">Trigger</th>
                  <th scope="col">Duration</th>
                </tr>
              </thead>
              <tbody>
                {state.entries.map((entry) => {
                  const status = historyStatusDisplay(entry.status)
                  const change =
                    entry.fromDigest || entry.toDigest
                      ? `${shortDigest(entry.fromDigest)} → ${shortDigest(entry.toDigest)}`
                      : entry.image
                  return (
                    <tr
                      key={entry.id}
                      className="du-table__row--open"
                      onClick={(event) => {
                        const target = event.target as HTMLElement
                        if (target.closest('button, a, input, label')) {
                          return
                        }
                        openEntry(entry)
                      }}
                    >
                      <td data-label="Time">
                        <button
                          type="button"
                          className="du-history-open"
                          aria-label={`Open update ${entry.id} for ${entry.container}`}
                          onClick={() => openEntry(entry)}
                        >
                          <span title={absoluteTime(entry.finishedAt)}>
                            {relativeTime(entry.finishedAt)}
                          </span>
                          <span className="du-history-open__exact">
                            {absoluteTime(entry.finishedAt)}
                          </span>
                        </button>
                      </td>
                      <td data-label="Container">
                        <div className="du-container-cell">
                          <div className="du-container-name">{entry.container}</div>
                          {entry.project ? (
                            <div className="du-container-project">{entry.project}</div>
                          ) : null}
                        </div>
                      </td>
                      <td data-label="Change">
                        <div className="du-history-change" title={entry.image}>
                          <span className="du-history-change__image">{entry.image}</span>
                          <span className="du-history-change__digest">{change}</span>
                        </div>
                      </td>
                      <td data-label="Status">
                        <Badge tone={status.tone}>{status.label}</Badge>
                      </td>
                      <td data-label="Trigger">{triggerLabel(entry.trigger)}</td>
                      <td data-label="Duration">{formatDuration(entry.durationMs)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>

          <nav className="du-history-pagination" aria-label="History pages">
            <span className="du-history-pagination__range">
              {first}–{last} of {state.total}
            </span>
            <div className="du-history-pagination__actions">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={offset === 0}
                onClick={previousPage}
              >
                Previous
              </Button>
              <span className="du-history-pagination__page">
                Page {page} of {pageCount}
              </span>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={offset + state.entries.length >= state.total}
                onClick={nextPage}
              >
                Next
              </Button>
            </div>
          </nav>
        </>
      ) : null}

      {selected ? <EntryDetails entry={selected} onClose={() => setSelected(null)} /> : null}
    </div>
  )
}
