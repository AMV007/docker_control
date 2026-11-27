import { fireEvent, screen, waitFor } from '@testing-library/react'

import { jsonResponse, mockFetch, session } from './test/http'
import { renderApp } from './test/renderApp'

describe('App authentication flows', () => {
  it('shows setup when no password exists and enters the app after creation', async () => {
    const fetchMock = mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse({ ...session, setupRequired: true })
      }
      if (url === '/api/setup') {
        return jsonResponse(
          { ...session, authenticated: true, setupRequired: false },
          { status: 201 },
        )
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/setup')
    expect(
      await screen.findByRole('heading', { name: 'Create your admin password' }),
    ).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Setup token'), { target: { value: 'test-setup-token' } })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'longenough1' } })
    fireEvent.change(screen.getByLabelText('Confirm password'), {
      target: { value: 'longenough1' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create password' }))

    expect(await screen.findByRole('heading', { name: 'Containers' })).toBeInTheDocument()

    const setupCall = fetchMock.mock.calls.find(([url]) => String(url) === '/api/setup')
    expect(setupCall).toBeDefined()
    const init = setupCall?.[1] as RequestInit
    expect(new Headers(init.headers).get('X-DockUp-Request')).toBe('1')
    expect(JSON.parse(String(init.body))).toEqual({
      password: 'longenough1',
      token: 'test-setup-token',
    })
  })

  it('validates setup password length and confirmation', async () => {
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse({ ...session, setupRequired: true })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/setup')
    await screen.findByRole('heading', { name: 'Create your admin password' })

    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'short' } })
    fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'different' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create password' }))

    expect(await screen.findByText('Use at least 10 characters.')).toBeInTheDocument()
    expect(screen.getByText('Passwords do not match.')).toBeInTheDocument()
  })

  it('shows a login error and then enters the app', async () => {
    let attempts = 0
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse(session)
      }
      if (url === '/api/login') {
        attempts += 1
        if (attempts === 1) {
          return jsonResponse(
            { error: 'invalid password', code: 'invalid_password' },
            { status: 401 },
          )
        }
        return jsonResponse({ authenticated: true })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/login')
    expect(await screen.findByRole('heading', { name: 'Sign in to DockUp' })).toBeInTheDocument()

    const password = screen.getByLabelText('Password')
    fireEvent.change(password, { target: { value: 'wrong-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByText('Incorrect password. Try again.')).toBeInTheDocument()

    fireEvent.change(password, { target: { value: 'correct-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('heading', { name: 'Containers' })).toBeInTheDocument()
  })

  it('disables sign in while the rate-limit window is active', async () => {
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse(session)
      }
      if (url === '/api/login') {
        return jsonResponse(
          { error: 'too many failed login attempts', code: 'rate_limited' },
          { status: 429, headers: { 'Retry-After': '2' } },
        )
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/login')
    await screen.findByRole('heading', { name: 'Sign in to DockUp' })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'wrong-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(
      await screen.findByText('Too many failed attempts. Wait before trying again.'),
    ).toBeInTheDocument()
    const button = screen.getByRole('button', { name: 'Sign in (2s)' })
    expect(button).toBeDisabled()
  })

  it('returns to login after signing out', async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === '/api/session') {
        return jsonResponse({ ...session, authenticated: true })
      }
      if (url === '/api/logout' && init.method === 'POST') {
        return jsonResponse(undefined, { status: 204 })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/containers')
    await screen.findByRole('heading', { name: 'Containers' })

    fireEvent.click(screen.getByRole('button', { name: /admin/i }))
    fireEvent.click(screen.getByRole('menuitem', { name: 'Sign out' }))

    expect(await screen.findByRole('heading', { name: 'Sign in to DockUp' })).toBeInTheDocument()
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([url]) => String(url) === '/api/logout')).toBe(true)
    })
  })

  it('moves focus into the account menu and restores it on Escape', async () => {
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse({ ...session, authenticated: true })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/containers')
    await screen.findByRole('heading', { name: 'Containers' })

    const trigger = screen.getByRole('button', { name: /admin/i })
    trigger.focus()
    fireEvent.click(trigger)
    const signOut = screen.getByRole('menuitem', { name: 'Sign out' })
    await waitFor(() => {
      expect(signOut).toHaveFocus()
    })

    fireEvent.keyDown(signOut, { key: 'Escape' })
    expect(screen.queryByRole('menuitem')).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })

  it('returns to login when a protected request reports an expired session', async () => {
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse({ ...session, authenticated: true })
      }
      if (url.startsWith('/api/overview') || url === '/api/containers') {
        return jsonResponse({ error: 'authentication required', code: 'unauthorized' }, { status: 401 })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/containers')
    expect(await screen.findByRole('heading', { name: 'Sign in to DockUp' })).toBeInTheDocument()
    expect(window.location.pathname).toBe('/login')
    expect(window.location.search).toContain('next=')
  })

  it('redirects unauthenticated routes to login and keeps the requested path', async () => {
    mockFetch((url) => {
      if (url === '/api/session') {
        return jsonResponse(session)
      }
      if (url === '/api/login') {
        return jsonResponse({ authenticated: true })
      }
      throw new Error(`unexpected request ${url}`)
    })

    renderApp('/history')
    await screen.findByRole('heading', { name: 'Sign in to DockUp' })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'correct-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('heading', { name: 'History' })).toBeInTheDocument()
  })
})
