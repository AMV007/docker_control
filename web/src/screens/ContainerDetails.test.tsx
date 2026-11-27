import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ComponentProps } from 'react'

import type { Container, HistoryEntry, RunSnapshot } from '../api/types'
import { jsonResponse, mockFetch } from '../test/http'
import { ContainerDetails } from './ContainerDetails'

const TIMESTAMP = '2026-11-27T08:00:00Z'

function makeContainer(overrides: Partial<Container> = {}): Container {
  return {
    id: 'id-web',
    name: 'web',
    image: 'nginx:1.27',
    tag: '1.27',
    imageId: 'sha256:localimage',
    repoDigests: ['nginx@sha256:localdigest'],
    state: 'running',
    health: 'healthy',
    project: 'stack',
    service: 'web',
    restartPolicy: 'unless-stopped',
    created: TIMESTAMP,
    networks: ['bridge'],
    ports: [{ containerPort: 80, hostPort: 8080, hostIp: '127.0.0.1', protocol: 'tcp' }],
    mounts: [
      {
        type: 'bind',
        source: '/srv/html',
        destination: '/usr/share/nginx/html',
        readOnly: true,
      },
    ],
    autoUpdate: true,
    policySource: 'ui',
    labels: { 'com.docker.compose.project': 'stack', owner: 'ops' },
    check: {
      status: 'available',
      remoteDigest: 'sha256:remotedigest',
      checkedAt: TIMESTAMP,
    },
    ...overrides,
  }
}

function makeEntry(overrides: Partial<HistoryEntry> = {}): HistoryEntry {
  return {
    id: 7,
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

function renderDetails(
  container = makeContainer(),
  history: HistoryEntry[] = [],
  overrides: Partial<ComponentProps<typeof ContainerDetails>> = {},
) {
  const handlers = {
    onClose: vi.fn(),
    onToggle: vi.fn(async () => true),
    onCheck: vi.fn(),
    onUpdate: vi.fn(),
  }
  mockFetch((url) => {
    if (url === '/api/containers/web') {
      return jsonResponse({ container, history })
    }
    throw new Error(`unexpected request ${url}`)
  })
  const view = render(
    <ContainerDetails
      name="web"
      run={null}
      busy={false}
      onClose={handlers.onClose}
      onToggle={handlers.onToggle}
      onCheck={handlers.onCheck}
      onUpdate={handlers.onUpdate}
      {...overrides}
    />,
  )
  return { view, ...handlers }
}

describe('container details', () => {
  it('loads inspect data and recent history', async () => {
    const { onCheck, onUpdate } = renderDetails(makeContainer(), [makeEntry()])

    expect(await screen.findByText('nginx:1.27')).toBeInTheDocument()
    expect(screen.getByText('sha256:localimage')).toBeInTheDocument()
    expect(screen.getByText('sha256:remotedigest')).toBeInTheDocument()
    expect(screen.getByText('127.0.0.1:8080 → 80/tcp')).toBeInTheDocument()
    expect(screen.getByText(/\/srv\/html → \/usr\/share\/nginx\/html/)).toBeInTheDocument()
    expect(screen.getByText('owner')).toBeInTheDocument()
    expect(screen.getByText('Container recreated')).toBeInTheDocument()
    expect(screen.getByText('Manual · 4s')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Check' }))
    expect(onCheck).toHaveBeenCalledWith(expect.objectContaining({ name: 'web' }))
    fireEvent.click(screen.getByRole('button', { name: 'Update' }))
    expect(onUpdate).toHaveBeenCalledWith(expect.objectContaining({ name: 'web' }))
  })

  it('shows an empty history state and saves a policy change', async () => {
    const { onToggle } = renderDetails()

    expect(await screen.findByText('No updates yet.')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('switch', { name: 'Auto-update for web' }))

    await waitFor(() => {
      expect(onToggle).toHaveBeenCalledWith(expect.objectContaining({ name: 'web' }), false)
    })
    await waitFor(() => {
      expect(screen.getByRole('switch', { name: 'Auto-update for web' })).not.toBeChecked()
    })
  })

  it('shows live progress for the open container', async () => {
    const run: RunSnapshot = {
      id: 'run-1',
      kind: 'update',
      trigger: 'manual',
      state: 'running',
      startedAt: TIMESTAMP,
      steps: [
        {
          time: TIMESTAMP,
          container: 'web',
          step: 'recreate',
          status: 'started',
          message: 'Replacing container',
        },
      ],
      summary: {
        checked: 0,
        updated: 0,
        upToDate: 0,
        rolledBack: 0,
        failed: 0,
        skipped: 0,
      },
    }
    renderDetails(makeContainer(), [], { run })

    expect(await screen.findByText('Update in progress')).toBeInTheDocument()
    expect(screen.getByText('Replacing container')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Update' })).toBeDisabled()
  })

  it('recovers from an inspect error', async () => {
    let calls = 0
    mockFetch((url) => {
      if (url === '/api/containers/web') {
        calls += 1
        if (calls === 1) {
          return jsonResponse({ error: 'Inspect failed' }, { status: 503 })
        }
        return jsonResponse({ container: makeContainer(), history: [] })
      }
      throw new Error(`unexpected request ${url}`)
    })

    render(
      <ContainerDetails
        name="web"
        run={null}
        busy={false}
        onClose={vi.fn()}
        onToggle={vi.fn(async () => true)}
        onCheck={vi.fn()}
        onUpdate={vi.fn()}
      />,
    )

    expect(await screen.findByText('Inspect failed')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('nginx:1.27')).toBeInTheDocument()
  })
})
