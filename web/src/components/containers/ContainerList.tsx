import type { Container } from '../../api/types'
import type { ContainerActivity } from '../../lib/containerDisplay'
import {
  checkError,
  checkSummary,
  healthLabel,
  stateLabel,
  stateTone,
  updateStatusDisplay,
} from '../../lib/containerDisplay'
import { absoluteTime, relativeTime } from '../../lib/format'
import { Badge } from '../Badge'
import { Button } from '../Button'
import { Spinner } from '../Spinner'
import { Toggle } from '../Toggle'

interface ContainerListProps {
  containers: Container[]
  grouped: boolean
  pending: Set<string>
  activity: Map<string, ContainerActivity>
  busy: boolean
  onOpen: (container: Container) => void
  onToggle: (container: Container, enabled: boolean) => void
  onCheck: (container: Container) => void
  onUpdate: (container: Container) => void
}

interface Group {
  key: string
  label: string
  containers: Container[]
}

function sortedContainers(containers: Container[]): Container[] {
  return [...containers].sort((left, right) => left.name.localeCompare(right.name))
}

function buildGroups(containers: Container[], grouped: boolean): Group[] {
  if (!grouped) {
    return [{ key: 'all', label: '', containers: sortedContainers(containers) }]
  }
  const projects = new Map<string, Container[]>()
  const standalone: Container[] = []
  for (const container of containers) {
    if (!container.project) {
      standalone.push(container)
      continue
    }
    const items = projects.get(container.project) ?? []
    items.push(container)
    projects.set(container.project, items)
  }
  const groups = [...projects.entries()]
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([project, items]) => ({
      key: project,
      label: project,
      containers: sortedContainers(items),
    }))
  if (standalone.length > 0) {
    groups.push({
      key: '__standalone',
      label: 'Standalone',
      containers: sortedContainers(standalone),
    })
  }
  return groups
}

function ActivityBadge({ activity }: { activity?: ContainerActivity }) {
  if (!activity) {
    return null
  }
  if (activity.status === 'failed') {
    return <Badge tone="danger">Failed</Badge>
  }
  return (
    <span className="du-row-activity">
      <Spinner />
      <span>{activity.status === 'checking' ? 'Checking' : 'Updating'}</span>
    </span>
  )
}

export function ContainerList({
  containers,
  grouped,
  pending,
  activity,
  busy,
  onOpen,
  onToggle,
  onCheck,
  onUpdate,
}: ContainerListProps) {
  const groups = buildGroups(containers, grouped)

  return (
    <div className="du-table-wrap">
      <table className="du-table">
        <caption className="du-sr-only">Docker containers and auto-update state</caption>
        <thead>
          <tr>
            <th scope="col">Container</th>
            <th scope="col">State</th>
            <th scope="col">Update</th>
            <th scope="col">Last update</th>
            <th scope="col">Auto-update</th>
            <th scope="col">
              <span className="du-sr-only">Actions</span>
            </th>
          </tr>
        </thead>
        {groups.map((group) => (
          <tbody key={group.key}>
            {group.label ? (
              <tr className="du-table__group">
                <th colSpan={6} scope="colgroup">
                  <span>{group.label}</span>
                  <span className="du-table__group-count">{group.containers.length}</span>
                </th>
              </tr>
            ) : null}
            {group.containers.map((container) => {
              const update = updateStatusDisplay(container.check)
              const health = healthLabel(container.health)
              const checkErrorMessage = checkError(container.check)
              const retryCheck = container.check.status === 'check-failed'
              const rowActivity = activity.get(container.name)
              const unsafe = Boolean(container.unsafeReason)
              const switching = pending.has(container.name)
              const isBusy = busy || Boolean(rowActivity)
              const lastUpdate = absoluteTime(container.lastUpdateAt)

              return (
                <tr
                  key={container.id || container.name}
                  aria-busy={rowActivity ? true : undefined}
                  className="du-table__row--open"
                  onClick={(event) => {
                    const target = event.target as HTMLElement
                    if (target.closest('button, a, input, label')) {
                      return
                    }
                    onOpen(container)
                  }}
                >
                  <td data-label="Container">
                    <div className="du-container-cell">
                      <button
                        type="button"
                        className="du-container-name du-container-name--button"
                        aria-label={`Open details for ${container.name}`}
                        onClick={() => onOpen(container)}
                      >
                        {container.name}
                      </button>
                      <div className="du-container-image" title={container.image}>
                        {container.image}
                      </div>
                      {container.project ? (
                        <div className="du-container-project">
                          {container.project}
                          {container.service ? ` / ${container.service}` : null}
                        </div>
                      ) : null}
                    </div>
                  </td>
                  <td data-label="State">
                    <Badge tone={stateTone(container.state, container.health)} dot>
                      {stateLabel(container.state)}
                    </Badge>
                    {health ? <div className="du-row-detail">Health: {health}</div> : null}
                  </td>
                  <td data-label="Update">
                    <Badge tone={update.tone}>{update.label}</Badge>
                    <ActivityBadge activity={rowActivity} />
                    {checkErrorMessage ? (
                      <div className="du-row-detail du-row-detail--error" title={checkErrorMessage}>
                        {checkErrorMessage}
                      </div>
                    ) : null}
                    <div className="du-row-detail">{checkSummary(container.check)}</div>
                  </td>
                  <td data-label="Last update">
                    {lastUpdate ? (
                      <span title={lastUpdate}>{relativeTime(container.lastUpdateAt)}</span>
                    ) : (
                      <span className="du-muted">Never</span>
                    )}
                  </td>
                  <td data-label="Auto-update">
                    <Toggle
                      checked={container.autoUpdate}
                      onChange={(enabled) => onToggle(container, enabled)}
                      label="Auto-update"
                      ariaLabel={`Auto-update for ${container.name}`}
                      disabled={unsafe || switching}
                      disabledReason={unsafe ? container.unsafeReason : undefined}
                    />
                    {switching ? <span className="du-row-saving">Saving…</span> : null}
                  </td>
                  <td data-label="Actions">
                    <div className="du-row-actions">
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        disabled={isBusy}
                        aria-label={`${retryCheck ? 'Retry check' : 'Check'} ${container.name}`}
                        onClick={() => onCheck(container)}
                      >
                        {retryCheck ? 'Retry' : 'Check'}
                      </Button>
                      <Button
                        type="button"
                        variant={container.check.status === 'available' ? 'primary' : 'secondary'}
                        size="sm"
                        disabled={isBusy || unsafe}
                        title={unsafe ? container.unsafeReason : undefined}
                        aria-label={`Update ${container.name}`}
                        onClick={() => onUpdate(container)}
                      >
                        Update
                      </Button>
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        ))}
      </table>
    </div>
  )
}
