import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'

import { api, setUnauthorizedHandler } from '../api/client'
import type { Session } from '../api/types'

type AuthStatus = 'loading' | 'ready' | 'error'

interface AuthContextValue {
  session: Session | null
  status: AuthStatus
  error: string | null
  refresh: () => Promise<void>
  setupPassword: (password: string, token: string) => Promise<void>
  login: (password: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null)
  const [status, setStatus] = useState<AuthStatus>('loading')
  const [error, setError] = useState<string | null>(null)

  const loadSession = useCallback(async () => {
    try {
      const next = await api.session()
      setSession(next)
      setStatus('ready')
      setError(null)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Cannot reach DockUp.')
      setStatus('error')
    }
  }, [])

  const refresh = useCallback(async () => {
    setStatus('loading')
    setError(null)
    await loadSession()
  }, [loadSession])

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setSession((current) => (current ? { ...current, authenticated: false } : current))
      setStatus('ready')
      setError(null)
    })
    return () => setUnauthorizedHandler(null)
  }, [])

  useEffect(() => {
    let active = true
    api
      .session()
      .then((next) => {
        if (!active) {
          return
        }
        setSession(next)
        setStatus('ready')
        setError(null)
      })
      .catch((cause: unknown) => {
        if (!active) {
          return
        }
        setError(cause instanceof Error ? cause.message : 'Cannot reach DockUp.')
        setStatus('error')
      })
    return () => {
      active = false
    }
  }, [])

  const setupPassword = useCallback(async (password: string, token: string) => {
    const next = await api.setup(password, token)
    setSession(next)
    setStatus('ready')
    setError(null)
  }, [])

  const login = useCallback(async (password: string) => {
    await api.login(password)
    setSession((current) => (current ? { ...current, authenticated: true, setupRequired: false } : current))
    setStatus('ready')
    setError(null)
  }, [])

  const logout = useCallback(async () => {
    await api.logout()
    setSession((current) => (current ? { ...current, authenticated: false } : current))
  }, [])

  const value = useMemo(
    () => ({ session, status, error, refresh, setupPassword, login, logout }),
    [error, login, logout, refresh, session, setupPassword, status],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (!context) {
    throw new Error('useAuth must be used inside AuthProvider')
  }
  return context
}
