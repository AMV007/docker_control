import type { ReactNode } from 'react'
import { Link, NavLink } from 'react-router-dom'

import { useAuth } from './AuthProvider'
import { AccountMenu } from '../components/AccountMenu'
import { Brand } from '../components/Brand'
import { ThemeToggle } from '../components/ThemeToggle'

const NAV_ITEMS = [
  { to: '/containers', label: 'Containers' },
  { to: '/history', label: 'History' },
  { to: '/settings', label: 'Settings' },
]

export function AppShell({ children }: { children: ReactNode }) {
  const { session } = useAuth()

  return (
    <div className="du-app">
      <a className="du-skip-link" href="#main-content">
        Skip to content
      </a>
      {session?.demo ? (
        <div className="du-demo" role="status">
          Demo mode — the fake Docker engine is active. Changes do not affect real containers.
        </div>
      ) : null}
      <header className="du-topbar">
        <Link className="du-topbar__brand" to="/containers" aria-label="DockUp home">
          <Brand />
        </Link>
        <nav className="du-nav" aria-label="Primary">
          {NAV_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) => (isActive ? 'du-nav__link du-nav__link--active' : 'du-nav__link')}
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="du-topbar__actions">
          <ThemeToggle />
          <AccountMenu />
        </div>
      </header>
      <main id="main-content" className="du-main" tabIndex={-1}>
        {children}
      </main>
    </div>
  )
}
