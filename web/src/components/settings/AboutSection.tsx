import type { ReactNode } from 'react'

import type { Overview, Session } from '../../api/types'
import { Badge } from '../Badge'
import { formatUptime } from '../../lib/format'

interface AboutSectionProps {
  overview: Overview | null
  overviewError: string | null
  session: Session | null
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="du-settings-about__row">
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

export function AboutSection({ overview, overviewError, session }: AboutSectionProps) {
  const version = overview?.version ?? session?.version ?? 'unknown'
  const timeZone = overview?.timeZone ?? session?.timeZone ?? 'unknown'
  return (
    <div className="du-settings-section">
      <section className="du-settings-block" aria-labelledby="about-runtime">
        <div className="du-settings-block__head">
          <div>
            <h2 id="about-runtime">About DockUp</h2>
            <p>Runtime information for this NAS installation.</p>
          </div>
          <div className="du-settings-about__badges">
            <Badge tone="info">v{version}</Badge>
            {overview?.demo ? <Badge tone="warning">Demo mode</Badge> : null}
          </div>
        </div>

        {overviewError ? (
          <p className="du-settings-note du-settings-note--error" role="alert">
            Live runtime status is unavailable: {overviewError}
          </p>
        ) : null}

        <dl className="du-settings-about">
          <Row label="Application">{version}</Row>
          <Row label="Docker Engine">
            {overview?.docker.connected
              ? `${overview.docker.version || 'connected'}${overview.docker.apiVersion ? ` · API ${overview.docker.apiVersion}` : ''}`
              : overview
                ? 'Not connected'
                : 'Unavailable'}
          </Row>
          <Row label="Platform">
            {overview?.docker.os
              ? `${overview.docker.os}${overview.docker.arch ? ` / ${overview.docker.arch}` : ''}`
              : 'Unavailable'}
          </Row>
          <Row label="Timezone">{timeZone}</Row>
          <Row label="Uptime">
            {overview ? formatUptime(overview.uptimeSeconds) : 'Unavailable'}
          </Row>
          <Row label="Data file">
            <code className="du-details__code">{overview?.dataPath || 'Unavailable'}</code>
          </Row>
          <Row label="Log file">
            <code className="du-details__code">{overview?.logPath || 'Unavailable'}</code>
          </Row>
          <Row label="Install notes">
            <a
              className="du-link"
              href="https://github.com/AMV007/docker_control/blob/master/README.md#install-on-synology"
              target="_blank"
              rel="noreferrer"
            >
              DockUp README on GitHub
            </a>
          </Row>
        </dl>
      </section>
    </div>
  )
}
