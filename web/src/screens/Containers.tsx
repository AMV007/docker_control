import { useCallback, useMemo, useState } from 'react'

import { api, ApiError } from '../api/client'
import type { Container, PolicySource, RunSnapshot } from '../api/types'
import { useToast } from '../app/ToastProvider'
import { Button } from '../components/Button'
import { Dialog } from '../components/Dialog'
import { Spinner } from '../components/Spinner'
import { ContainerList } from '../components/containers/ContainerList'
import { ProgressDrawer } from '../components/containers/ProgressDrawer'
import { SchedulerStatus, SummaryCards } from '../components/containers/SummaryCards'
import { useDashboardData } from '../hooks/useDashboardData'
import { useRunStream } from '../hooks/useRunStream'
import { ContainerDetails } from './ContainerDetails'
import { containerActivity, updateStatusDisplay } from '../lib/containerDisplay'
import { isProblem } from '../lib/problems'

type Filter = 'all' | 'enabled' | 'updates' | 'problems'

const FILTERS: { value: Filter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'enabled', label: 'Enabled' },
  { value: 'updates', label: 'Updates' },
  { value: 'problems', label: 'Problems' },
]

function matchesFilter(
  container: Container,
  filter: Filter,
  lastRunProblems?: ReadonlySet<string>,
): boolean {
  switch (filter) {
    case 'enabled':
      return container.autoUpdate
    case 'updates':
      return container.check.status === 'available'
    case 'problems':
      return isProblem(container, lastRunProblems)
    default:
      return true
  }
}

function matchesQuery(container: Container, query: string): boolean {
  if (!query) {
    return true
  }
  return [
    container.name,
    container.image,
    container.tag,
    container.project,
    container.service,
  ].some((value) => value?.toLowerCase().includes(query))
}

function actionErrorMessage(cause: unknown): string {
  if (cause instanceof ApiError) {
    if (cause.code === 'run_in_progress') {
      return 'Another run is already in progress. Wait for it to finish and try again.'
    }
    return cause.message
  }
  return cause instanceof Error ? cause.message : 'The action could not be completed.'
}

function SearchIcon() {
  return (
    <svg viewBox="0 0 20 20" aria-hidden="true">
      <circle cx="8.5" cy="8.5" r="5.5" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="m13 13 4 4" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}

function RefreshIcon() {
  return (
    <svg viewBox="0 0 20 20" aria-hidden="true">
      <path
        d="M16 8a6.5 6.5 0 1 0 .3 3.4M16 3v5h-5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

function DashboardSkeleton() {
  return (
    <div
      className="du-dashboard-skeleton"
      role="status"
      aria-label="Loading containers"
      aria-busy="true"
    >
      <div className="du-toolbar">
        <span className="du-skeleton du-skeleton--search" />
        <span className="du-skeleton du-skeleton--tabs" />
      </div>
      <div className="du-table-wrap">
        <div className="du-table-skeleton">
          {Array.from({ length: 6 }, (_, index) => (
            <div className="du-table-skeleton__row" key={index}>
              <span className="du-skeleton du-skeleton--name" />
              <span className="du-skeleton du-skeleton--badge" />
              <span className="du-skeleton du-skeleton--badge" />
              <span className="du-skeleton du-skeleton--short" />
              <span className="du-skeleton du-skeleton--toggle" />
              <span className="du-skeleton du-skeleton--button" />
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function EmptyState({ filtered, onClear }: { filtered: boolean; onClear: () => void }) {
  return (
    <section className="du-empty" aria-labelledby="containers-empty-title">
      <span className="du-empty__icon" aria-hidden="true">
        <svg viewBox="0 0 48 48">
          <path
            d="M10 14h28v22a4 4 0 0 1-4 4H14a4 4 0 0 1-4-4V14Z"
            fill="none"
            stroke="currentColor"
            strokeWidth="3"
          />
          <path d="M10 20h28" stroke="currentColor" strokeWidth="3" />
          <path
            d="M24 34V25m0 0-4 4m4-4 4 4"
            fill="none"
            stroke="currentColor"
            strokeWidth="3"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </span>
      <h2 id="containers-empty-title">
        {filtered ? 'No matching containers' : 'No containers found'}
      </h2>
      {filtered ? (
        <>
          <p>Try another search or clear the active filter.</p>
          <Button type="button" variant="secondary" onClick={onClear}>
            Clear filters
          </Button>
        </>
      ) : (
        <p>
          DockUp could not find any Docker containers. Create one in Container Manager, then refresh
          this page.
        </p>
      )}
    </section>
  )
}

export function ContainersScreen() {
  const {
    status,
    overview,
    containers,
    error,
    refreshError,
    overviewError,
    refreshing,
    reload,
    updateContainer,
  } = useDashboardData()
  const { toast } = useToast()
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [grouped, setGrouped] = useState(true)
  const [pending, setPending] = useState<Set<string>>(() => new Set())
  const [starting, setStarting] = useState<string | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [runNowOpen, setRunNowOpen] = useState(false)
  const [updateTarget, setUpdateTarget] = useState<Container | null>(null)
  const [detailsName, setDetailsName] = useState<string | null>(null)

  const handleRunStarted = useCallback(() => {
    setDrawerOpen(true)
  }, [])
  const handleRunFinished = useCallback(() => {
    void reload()
  }, [reload])
  const { run, connection, track } = useRunStream({
    onStarted: handleRunStarted,
    onFinished: handleRunFinished,
  })

  const busy = run?.state === 'running' || starting !== null
  const activity = useMemo(() => containerActivity(run), [run])
  const normalizedQuery = query.trim().toLowerCase()
  const lastRunProblems = useMemo(
    () => new Set(overview?.lastRun?.problems ?? []),
    [overview?.lastRun?.problems],
  )
  const filtered = containers.filter(
    (container) =>
      matchesFilter(container, filter, lastRunProblems) &&
      matchesQuery(container, normalizedQuery),
  )

  const counts = useMemo(
    () => ({
      all: containers.length,
      enabled: containers.filter((container) => container.autoUpdate).length,
      updates: containers.filter((container) => container.check.status === 'available').length,
      problems: containers.filter((container) => isProblem(container, lastRunProblems)).length,
    }),
    [containers, lastRunProblems],
  )

  const markPending = useCallback((name: string, enabled: boolean) => {
    setPending((current) => {
      const next = new Set(current)
      if (enabled) {
        next.add(name)
      } else {
        next.delete(name)
      }
      return next
    })
  }, [])

  const startRun = useCallback(
    async (label: string, start: () => Promise<RunSnapshot>): Promise<boolean> => {
      setStarting(label)
      try {
        const started = await start()
        track(started)
        setDrawerOpen(true)
        return true
      } catch (cause) {
        toast({
          title: 'Could not start the run',
          message: actionErrorMessage(cause),
          tone: 'error',
        })
        return false
      } finally {
        setStarting(null)
      }
    },
    [toast, track],
  )

  const togglePolicy = useCallback(
    async (container: Container, enabled: boolean): Promise<boolean> => {
      const name = container.name
      const previous: { autoUpdate: boolean; policySource?: PolicySource } = {
        autoUpdate: container.autoUpdate,
        policySource: container.policySource,
      }
      updateContainer(name, { autoUpdate: enabled, policySource: 'ui' })
      markPending(name, true)
      try {
        const policy = await api.patchPolicy(name, enabled)
        updateContainer(name, {
          autoUpdate: policy.autoUpdate,
          policySource: policy.source,
        })
        toast({
          title: policy.autoUpdate ? 'Auto-update enabled' : 'Auto-update disabled',
          message: name,
          tone: 'success',
        })
        return true
      } catch (cause) {
        updateContainer(name, previous)
        toast({
          title: 'Could not change auto-update',
          message: actionErrorMessage(cause),
          tone: 'error',
        })
        return false
      } finally {
        markPending(name, false)
      }
    },
    [markPending, toast, updateContainer],
  )

  const checkContainer = useCallback(
    (container: Container) => {
      void startRun(`check:${container.name}`, () => api.checkContainer(container.name))
    },
    [startRun],
  )

  const checkAll = useCallback(() => {
    void startRun('check-all', api.checkAll)
  }, [startRun])

  const confirmRunNow = useCallback(async () => {
    const started = await startRun('run-now', api.runNow)
    if (started) {
      setRunNowOpen(false)
    }
  }, [startRun])

  const confirmUpdate = useCallback(async () => {
    if (!updateTarget) {
      return
    }
    const started = await startRun(`update:${updateTarget.name}`, () =>
      api.updateContainer(updateTarget.name),
    )
    if (started) {
      setUpdateTarget(null)
    }
  }, [startRun, updateTarget])

  const openDetails = useCallback((container: Container) => {
    setDetailsName(container.name)
  }, [])

  const closeDetails = useCallback(() => {
    setDetailsName(null)
  }, [])

  const checkFromDetails = useCallback(
    (container: Container) => {
      setDetailsName(null)
      checkContainer(container)
    },
    [checkContainer],
  )

  const updateFromDetails = useCallback((container: Container) => {
    setDetailsName(null)
    setUpdateTarget(container)
  }, [])

  const clearFilters = () => {
    setQuery('')
    setFilter('all')
  }

  const refresh = useCallback(() => {
    void reload()
  }, [reload])

  const targetStatus = updateTarget ? updateStatusDisplay(updateTarget.check) : null

  return (
    <div className="du-page">
      <header className="du-page__header">
        <div>
          <p className="du-eyebrow">Dashboard</p>
          <h1 className="du-page__title">Containers</h1>
          <p className="du-page__subtitle">
            Auto-update policies, image status and live run progress.
          </p>
        </div>
        <div className="du-dashboard-tools">
          {status !== 'error' && overview ? (
            <SchedulerStatus overview={overview} running={run?.state === 'running'} />
          ) : null}
          <div className="du-dashboard-actions">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              loading={starting === 'check-all'}
              disabled={busy || status !== 'ready'}
              onClick={checkAll}
            >
              Check now
            </Button>
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={busy || status !== 'ready'}
              onClick={() => setRunNowOpen(true)}
            >
              Run now
            </Button>
            <button
              type="button"
              className="du-icon-button"
              aria-label="Refresh containers"
              title="Refresh containers"
              onClick={refresh}
              disabled={refreshing || status === 'loading'}
            >
              {refreshing ? <Spinner /> : <RefreshIcon />}
            </button>
          </div>
        </div>
      </header>

      {status !== 'error' && overview ? (
        <SummaryCards
          containers={containers}
          overview={overview}
          lastRun={run}
          loading={status === 'loading'}
        />
      ) : null}

      {status !== 'error' && overviewError ? (
        <div className="du-alert" role="alert">
          <div>
            <strong>Summary and schedule data are unavailable.</strong> {overviewError}
          </div>
          <Button type="button" variant="secondary" size="sm" onClick={refresh}>
            Retry
          </Button>
        </div>
      ) : null}

      {refreshError ? (
        <div className="du-alert" role="alert">
          <div>
            <strong>Refresh failed.</strong> {refreshError}
          </div>
          <Button type="button" variant="secondary" size="sm" onClick={refresh}>
            Retry
          </Button>
        </div>
      ) : null}

      {status === 'loading' ? <DashboardSkeleton /> : null}

      {status === 'error' ? (
        <section className="du-error-state" role="alert">
          <h2>Cannot load containers</h2>
          <p>{error}</p>
          <Button type="button" onClick={() => void reload(true)}>
            Try again
          </Button>
        </section>
      ) : null}

      {status === 'ready' ? (
        <>
          <div className="du-toolbar">
            <label className="du-search">
              <SearchIcon />
              <span className="du-sr-only">Search containers</span>
              <input
                type="search"
                value={query}
                placeholder="Search name, image or project"
                onChange={(event) => setQuery(event.target.value)}
              />
            </label>
            <div className="du-filter-tabs" role="group" aria-label="Filter containers">
              {FILTERS.map((item) => (
                <button
                  key={item.value}
                  type="button"
                  className={
                    filter === item.value
                      ? 'du-filter-tabs__tab du-filter-tabs__tab--active'
                      : 'du-filter-tabs__tab'
                  }
                  aria-pressed={filter === item.value}
                  onClick={() => setFilter(item.value)}
                >
                  {item.label}
                  <span className="du-filter-tabs__count">{counts[item.value]}</span>
                </button>
              ))}
            </div>
            <label className="du-group-toggle">
              <input
                type="checkbox"
                checked={grouped}
                onChange={(event) => setGrouped(event.target.checked)}
              />
              Group by project
            </label>
          </div>

          {containers.length === 0 ? (
            <EmptyState filtered={false} onClear={clearFilters} />
          ) : filtered.length === 0 ? (
            <EmptyState filtered onClear={clearFilters} />
          ) : (
            <ContainerList
              containers={filtered}
              grouped={grouped}
              pending={pending}
              activity={activity}
              busy={busy}
              onToggle={(container, enabled) => void togglePolicy(container, enabled)}
              onOpen={openDetails}
              onCheck={checkContainer}
              onUpdate={setUpdateTarget}
            />
          )}
        </>
      ) : null}

      <ProgressDrawer
        open={drawerOpen}
        run={run}
        connection={connection}
        onClose={() => setDrawerOpen(false)}
      />

      {detailsName ? (
        <ContainerDetails
          key={detailsName}
          name={detailsName}
          run={run}
          busy={busy}
          onClose={closeDetails}
          onToggle={togglePolicy}
          onCheck={checkFromDetails}
          onUpdate={updateFromDetails}
        />
      ) : null}

      <Dialog
        open={runNowOpen}
        title="Run checks and updates?"
        onClose={() => {
          if (starting !== 'run-now') {
            setRunNowOpen(false)
          }
        }}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setRunNowOpen(false)}
              disabled={starting === 'run-now'}
            >
              Cancel
            </Button>
            <Button
              type="button"
              loading={starting === 'run-now'}
              disabled={busy}
              onClick={() => void confirmRunNow()}
            >
              Run now
            </Button>
          </>
        }
      >
        <p>
          DockUp will check every enabled container, then pull and recreate the ones with a newer
          image. Maintenance windows are ignored for manual runs.
        </p>
        <p className="du-dialog__note">
          Containers are restarted during an update. The previous container is restored if the new
          one fails its health check.
        </p>
      </Dialog>

      <Dialog
        open={updateTarget !== null}
        title={updateTarget ? `Update ${updateTarget.name}?` : 'Update container?'}
        onClose={() => {
          if (starting !== `update:${updateTarget?.name}`) {
            setUpdateTarget(null)
          }
        }}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setUpdateTarget(null)}
              disabled={starting !== null}
            >
              Cancel
            </Button>
            <Button
              type="button"
              loading={starting === `update:${updateTarget?.name}`}
              disabled={busy}
              onClick={() => void confirmUpdate()}
            >
              Update container
            </Button>
          </>
        }
      >
        {updateTarget ? (
          <>
            <p className="du-dialog__mono">{updateTarget.image}</p>
            {updateTarget.check.status === 'available' ? (
              <p>
                A newer image is available. DockUp will pull it, replace the container and remove
                the previous one after the health check passes.
              </p>
            ) : (
              <p>
                No newer image is known right now. DockUp will still pull the image and update only
                if its digest changed.
              </p>
            )}
            <p className="du-dialog__note">
              {targetStatus ? `Current status: ${targetStatus.label}. ` : null}
              The container will be unavailable briefly while it restarts.
            </p>
          </>
        ) : null}
      </Dialog>
    </div>
  )
}
