import { useEffect, useState, type ReactNode } from 'react'

import { api } from '../api/client'
import type { Container, ContainerDetailResponse, HistoryEntry, RunSnapshot } from '../api/types'
import { Badge } from '../components/Badge'
import { Button } from '../components/Button'
import { Dialog } from '../components/Dialog'
import { Spinner } from '../components/Spinner'
import { Toggle } from '../components/Toggle'
import {
  containerActivity,
  historyStatusDisplay,
  stateLabel,
  stateTone,
  stepLabel,
  triggerLabel,
  updateStatusDisplay,
} from '../lib/containerDisplay'
import { absoluteTime, formatDuration, relativeTime, shortDigest } from '../lib/format'

interface ContainerDetailsProps {
  name: string
  run: RunSnapshot | null
  busy: boolean
  onClose: () => void
  onToggle: (container: Container, enabled: boolean) => Promise<boolean>
  onCheck: (container: Container) => void
  onUpdate: (container: Container) => void
}

type DetailState =
  | { status: 'loading'; detail: null; error: null }
  | { status: 'ready'; detail: ContainerDetailResponse; error: null }
  | { status: 'error'; detail: null; error: string }

function errorMessage(cause: unknown): string {
  return cause instanceof Error ? cause.message : 'DockUp could not load container details.'
}

function formatPort(port: NonNullable<Container['ports']>[number]): string {
  const host = port.hostPort ? `${port.hostIp ? `${port.hostIp}:` : ''}${port.hostPort} → ` : ''
  return `${host}${port.containerPort}/${port.protocol}`
}

function InfoRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="du-details__row">
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

function HistoryItem({ entry }: { entry: HistoryEntry }) {
  const status = historyStatusDisplay(entry.status)
  const change =
    entry.fromDigest || entry.toDigest
      ? `${shortDigest(entry.fromDigest)} → ${shortDigest(entry.toDigest)}`
      : entry.image
  return (
    <li className="du-details__history-item">
      <div className="du-details__history-head">
        <Badge tone={status.tone}>{status.label}</Badge>
        <span title={absoluteTime(entry.finishedAt)}>{relativeTime(entry.finishedAt)}</span>
      </div>
      <p className="du-details__history-change" title={entry.message}>
        {change}
      </p>
      {entry.message ? (
        <p className="du-details__history-message" title={entry.message}>
          {entry.message}
        </p>
      ) : null}
      <p className="du-details__history-meta">
        {triggerLabel(entry.trigger)} · {formatDuration(entry.durationMs)}
      </p>
    </li>
  )
}

export function ContainerDetails({
  name,
  run,
  busy,
  onClose,
  onToggle,
  onCheck,
  onUpdate,
}: ContainerDetailsProps) {
  const [state, setState] = useState<DetailState>({ status: 'loading', detail: null, error: null })
  const [attempt, setAttempt] = useState(0)
  const [savingPolicy, setSavingPolicy] = useState(false)
  const activity = containerActivity(run).get(name)
  const refreshKey = run?.finishedAt

  useEffect(() => {
    let active = true
    api
      .container(name)
      .then((detail) => {
        if (active) {
          setState({ status: 'ready', detail, error: null })
        }
      })
      .catch((cause: unknown) => {
        if (active) {
          setState({ status: 'error', detail: null, error: errorMessage(cause) })
        }
      })
    return () => {
      active = false
    }
  }, [name, attempt, refreshKey])

  const retry = () => {
    setState({ status: 'loading', detail: null, error: null })
    setAttempt((value) => value + 1)
  }

  const togglePolicy = async (container: Container, enabled: boolean) => {
    setSavingPolicy(true)
    try {
      const saved = await onToggle(container, enabled)
      if (saved) {
        setState((current) =>
          current.status === 'ready'
            ? {
                ...current,
                detail: {
                  ...current.detail,
                  container: {
                    ...current.detail.container,
                    autoUpdate: enabled,
                    policySource: 'ui',
                  },
                },
              }
            : current,
        )
      }
    } catch {
      return
    } finally {
      setSavingPolicy(false)
    }
  }

  const container = state.status === 'ready' ? state.detail.container : null
  const update = container ? updateStatusDisplay(container.check) : null
  const labels = container?.labels
    ? Object.entries(container.labels).sort(([a], [b]) => a.localeCompare(b))
    : []
  const history = state.status === 'ready' ? state.detail.history.slice(0, 5) : []

  return (
    <Dialog
      open
      variant="panel"
      title={container?.name ?? name}
      onClose={onClose}
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose}>
            Close
          </Button>
          <Button
            type="button"
            variant="secondary"
            disabled={!container || busy || Boolean(activity)}
            onClick={() => container && onCheck(container)}
          >
            Check
          </Button>
          <Button
            type="button"
            disabled={!container || busy || Boolean(activity) || Boolean(container?.unsafeReason)}
            title={container?.unsafeReason}
            onClick={() => container && onUpdate(container)}
          >
            Update
          </Button>
        </>
      }
    >
      {state.status === 'loading' ? (
        <div className="du-details__loading" role="status">
          <Spinner />
          <span>Inspecting container…</span>
        </div>
      ) : null}

      {state.status === 'error' ? (
        <div className="du-alert" role="alert">
          <div>
            <strong>Could not load {name}.</strong> {state.error}
          </div>
          <Button type="button" variant="secondary" size="sm" onClick={retry}>
            Retry
          </Button>
        </div>
      ) : null}

      {container && update ? (
        <div className="du-details">
          {activity ? (
            <div
              className={
                activity.status === 'failed'
                  ? 'du-details__activity du-details__activity--failed'
                  : 'du-details__activity'
              }
              role="status"
            >
              {activity.status === 'failed' ? null : <Spinner />}
              <div>
                <strong>
                  {activity.status === 'checking'
                    ? 'Check in progress'
                    : activity.status === 'updating'
                      ? 'Update in progress'
                      : 'Run failed'}
                </strong>
                <p>{activity.step.message || stepLabel(activity.step.step)}</p>
              </div>
            </div>
          ) : null}

          <div className="du-details__lead">
            <div>
              <p className="du-details__image" title={container.image}>
                {container.image}
              </p>
              <p className="du-details__sub">
                {container.project
                  ? `${container.project}${container.service ? ` / ${container.service}` : ''}`
                  : 'Standalone container'}
              </p>
            </div>
            <div className="du-details__badges">
              <Badge tone={update.tone}>{update.label}</Badge>
              {container.unsafeReason ? <Badge tone="warning">Unsafe</Badge> : null}
            </div>
          </div>

          {container.unsafeReason ? (
            <p className="du-details__warning" role="note">
              {container.unsafeReason}
            </p>
          ) : null}

          <div className="du-details__policy">
            <Toggle
              checked={container.autoUpdate}
              onChange={(enabled) => void togglePolicy(container, enabled)}
              label="Auto-update"
              ariaLabel={`Auto-update for ${container.name}`}
              disabled={Boolean(container.unsafeReason) || savingPolicy}
              disabledReason={container.unsafeReason}
              description={
                container.policySource
                  ? `Policy source: ${container.policySource}`
                  : 'No explicit policy source'
              }
            />
            {savingPolicy ? <span className="du-row-saving">Saving…</span> : null}
          </div>

          <section className="du-details__section" aria-labelledby="details-overview">
            <h3 id="details-overview">Overview</h3>
            <dl className="du-details__grid">
              <InfoRow label="State">
                <Badge tone={stateTone(container.state, container.health)} dot>
                  {stateLabel(container.state)}
                </Badge>
                {container.health && !['none', 'no-healthcheck'].includes(container.health) ? (
                  <span className="du-details__muted"> · health: {container.health}</span>
                ) : null}
              </InfoRow>
              <InfoRow label="Restart policy">{container.restartPolicy || '—'}</InfoRow>
              <InfoRow label="Created">
                <span title={absoluteTime(container.created)}>{relativeTime(container.created)}</span>
              </InfoRow>
              <InfoRow label="Local image ID">
                <code className="du-details__code">{container.imageId || '—'}</code>
              </InfoRow>
              <InfoRow label="Local digest">
                {container.repoDigests?.length ? (
                  <div className="du-details__stack">
                    {container.repoDigests.map((digest) => (
                      <code className="du-details__code" key={digest}>
                        {digest}
                      </code>
                    ))}
                  </div>
                ) : (
                  '—'
                )}
              </InfoRow>
              <InfoRow label="Remote digest">
                <code className="du-details__code">{container.check.remoteDigest || '—'}</code>
              </InfoRow>
              <InfoRow label="Last check">
                {container.check.checkedAt ? (
                  <span title={absoluteTime(container.check.checkedAt)}>
                    {relativeTime(container.check.checkedAt)}
                  </span>
                ) : (
                  'Not checked yet'
                )}
                {container.check.error ? (
                  <span className="du-details__error"> · {container.check.error}</span>
                ) : null}
              </InfoRow>
            </dl>
          </section>

          <section className="du-details__section" aria-labelledby="details-network">
            <h3 id="details-network">Network and storage</h3>
            <dl className="du-details__grid">
              <InfoRow label="Networks">
                {container.networks?.length ? container.networks.join(', ') : '—'}
              </InfoRow>
              <InfoRow label="Ports">
                {container.ports?.length ? (
                  <div className="du-details__stack">
                    {container.ports.map((port, index) => (
                      <span key={`${port.containerPort}-${port.protocol}-${index}`}>
                        {formatPort(port)}
                      </span>
                    ))}
                  </div>
                ) : (
                  '—'
                )}
              </InfoRow>
              <InfoRow label="Mounts">
                {container.mounts?.length ? (
                  <div className="du-details__stack">
                    {container.mounts.map((mount, index) => (
                      <span key={`${mount.destination}-${index}`}>
                        {mount.source || mount.name || mount.type} → {mount.destination}
                        {mount.readOnly ? ' (read-only)' : ''}
                      </span>
                    ))}
                  </div>
                ) : (
                  '—'
                )}
              </InfoRow>
            </dl>
          </section>

          <section className="du-details__section" aria-labelledby="details-labels">
            <h3 id="details-labels">Labels</h3>
            {labels.length ? (
              <dl className="du-details__labels">
                {labels.map(([key, value]) => (
                  <div className="du-details__label" key={key}>
                    <dt title={key}>{key}</dt>
                    <dd title={value}>{value || '—'}</dd>
                  </div>
                ))}
              </dl>
            ) : (
              <p className="du-details__muted">No labels.</p>
            )}
          </section>

          <section className="du-details__section" aria-labelledby="details-history">
            <div className="du-details__section-head">
              <h3 id="details-history">Recent updates</h3>
              <span className="du-details__muted">Last 5</span>
            </div>
            {history.length ? (
              <ul className="du-details__history">
                {history.map((entry) => (
                  <HistoryItem key={entry.id} entry={entry} />
                ))}
              </ul>
            ) : (
              <div className="du-details__empty">
                <strong>No updates yet.</strong>
                <p>This container has no recorded update attempts.</p>
              </div>
            )}
          </section>
        </div>
      ) : null}
    </Dialog>
  )
}
