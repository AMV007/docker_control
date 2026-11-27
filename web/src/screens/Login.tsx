import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'

import { ApiError } from '../api/client'
import { useAuth } from '../app/AuthProvider'
import { safeNext } from '../app/safeNext'
import { AuthLayout } from '../components/AuthLayout'
import { Button } from '../components/Button'
import { PasswordField } from '../components/PasswordField'

export function LoginScreen() {
  const { session, login, refresh } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const [password, setPassword] = useState('')
  const [fieldError, setFieldError] = useState<string | undefined>()
  const [formError, setFormError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [retrySeconds, setRetrySeconds] = useState(0)

  useEffect(() => {
    if (retrySeconds <= 0) {
      return
    }
    const timeout = window.setTimeout(() => setRetrySeconds((current) => Math.max(0, current - 1)), 1000)
    return () => window.clearTimeout(timeout)
  }, [retrySeconds])

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (retrySeconds > 0 || submitting) {
      return
    }
    if (!password) {
      setFieldError('Enter your password.')
      return
    }
    setFieldError(undefined)
    setFormError(null)
    setSubmitting(true)
    try {
      await login(password)
      navigate(next, { replace: true })
    } catch (cause) {
      if (cause instanceof ApiError) {
        if (cause.code === 'setup_required') {
          await refresh()
          navigate('/setup', { replace: true })
          return
        }
        if (cause.code === 'rate_limited') {
          setRetrySeconds(cause.retryAfter ?? 60)
          setFormError('Too many failed attempts. Wait before trying again.')
          return
        }
        if (cause.code === 'invalid_password') {
          setFieldError('Incorrect password. Try again.')
          return
        }
        setFormError(cause.message)
      } else {
        setFormError('Could not sign in. Try again.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthLayout
      title="Sign in to DockUp"
      subtitle="Enter the admin password for this NAS to review and update Docker containers."
      version={session?.version ?? ''}
      demo={session?.demo ?? false}
    >
      <form className="du-form" onSubmit={(event) => void submit(event)} noValidate>
        {formError ? (
          <p className="du-form__error" role="alert">
            {formError}
          </p>
        ) : null}
        <PasswordField
          label="Password"
          value={password}
          autoComplete="current-password"
          autoFocus
          error={fieldError}
          onChange={(event) => setPassword(event.target.value)}
        />
        <Button
          type="submit"
          className="du-form__submit"
          loading={submitting}
          disabled={retrySeconds > 0}
        >
          {retrySeconds > 0 ? `Sign in (${retrySeconds}s)` : 'Sign in'}
        </Button>
        <p className="du-form__note">
          Version {session?.version ?? 'unknown'} · Time zone {session?.timeZone ?? 'local'}
        </p>
      </form>
    </AuthLayout>
  )
}
