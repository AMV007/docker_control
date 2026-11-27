import { Navigate, Outlet, Route, Routes, useLocation, useSearchParams } from 'react-router-dom'

import { useAuth } from './AuthProvider'
import { safeNext } from './safeNext'
import { AppShell } from './AppShell'
import { Button } from '../components/Button'
import { FullPageStatus } from '../components/FullPageStatus'
import { ComingSoonScreen } from '../screens/ComingSoon'
import { ContainersScreen } from '../screens/Containers'
import { LoginScreen } from '../screens/Login'
import { SetupScreen } from '../screens/Setup'

function SessionLoading() {
  return (
    <FullPageStatus
      title="Connecting to DockUp"
      message="Checking the admin session for this NAS."
    />
  )
}

function SessionError() {
  const { error, refresh } = useAuth()
  return (
    <FullPageStatus
      tone="error"
      title="DockUp is unavailable"
      message={error ?? 'The service did not answer. Check that DockUp is running.'}
      action={
        <Button type="button" onClick={() => void refresh()}>
          Try again
        </Button>
      }
    />
  )
}

function SetupGate() {
  const { session } = useAuth()
  if (!session) {
    return null
  }
  if (session.authenticated) {
    return <Navigate to="/containers" replace />
  }
  if (!session.setupRequired) {
    return <Navigate to="/login" replace />
  }
  return <SetupScreen />
}

function LoginGate() {
  const { session } = useAuth()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  if (!session) {
    return null
  }
  if (session.authenticated) {
    return <Navigate to={next} replace />
  }
  if (session.setupRequired) {
    return <Navigate to="/setup" replace />
  }
  return <LoginScreen />
}

function ProtectedLayout() {
  const { session } = useAuth()
  const location = useLocation()
  if (!session) {
    return null
  }
  if (!session.authenticated) {
    const next = encodeURIComponent(location.pathname + location.search)
    return <Navigate to={session.setupRequired ? '/setup' : `/login?next=${next}`} replace />
  }
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  )
}

function RootRedirect() {
  const { session } = useAuth()
  if (!session) {
    return null
  }
  if (session.authenticated) {
    return <Navigate to="/containers" replace />
  }
  return <Navigate to={session.setupRequired ? '/setup' : '/login'} replace />
}

export function AppRoutes() {
  const { status } = useAuth()

  if (status === 'loading') {
    return <SessionLoading />
  }
  if (status === 'error') {
    return <SessionError />
  }

  return (
    <Routes>
      <Route path="/setup" element={<SetupGate />} />
      <Route path="/login" element={<LoginGate />} />
      <Route element={<ProtectedLayout />}>
        <Route path="/containers" element={<ContainersScreen />} />
        <Route
          path="/history"
          element={
            <ComingSoonScreen
              title="History"
              description="Every update attempt, with digests, status and duration."
            />
          }
        />
        <Route
          path="/settings"
          element={
            <ComingSoonScreen
              title="Settings"
              description="Schedule, notifications, registries and security."
            />
          }
        />
      </Route>
      <Route path="*" element={<RootRedirect />} />
    </Routes>
  )
}
