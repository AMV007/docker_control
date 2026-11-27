import { useId, type ReactNode } from 'react'

import { Badge } from './Badge'
import { Brand } from './Brand'
import { ThemeToggle } from './ThemeToggle'

interface AuthLayoutProps {
  title: string
  subtitle: string
  version: string
  demo: boolean
  children: ReactNode
}

export function AuthLayout({ title, subtitle, version, demo, children }: AuthLayoutProps) {
  const titleId = useId()

  return (
    <div className="du-auth">
      <header className="du-auth__header">
        <Brand />
        <div className="du-auth__header-actions">
          {demo ? <Badge tone="info">Demo mode</Badge> : null}
          <ThemeToggle />
        </div>
      </header>
      <main id="main-content" className="du-auth__main">
        <section className="du-auth__card" aria-labelledby={titleId}>
          <div className="du-auth__mark" aria-hidden="true">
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
          </div>
          <p className="du-eyebrow">Synology Docker auto-updater</p>
          <h1 id={titleId} className="du-auth__title">
            {title}
          </h1>
          <p className="du-auth__subtitle">{subtitle}</p>
          {children}
        </section>
      </main>
      <footer className="du-auth__footer">
        <span>DockUp {version}</span>
        <span aria-hidden="true">·</span>
        <span>Private to this NAS</span>
      </footer>
    </div>
  )
}
