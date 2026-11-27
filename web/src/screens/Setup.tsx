import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'

import { ApiError } from '../api/client'
import { useAuth } from '../app/AuthProvider'
import { AuthLayout } from '../components/AuthLayout'
import { Button } from '../components/Button'
import { PasswordField } from '../components/PasswordField'
import { TextField } from '../components/TextField'
import { validateNewPassword, type PasswordErrors } from '../lib/password'

export function SetupScreen() {
  const { session, setupPassword, refresh } = useAuth()
  const navigate = useNavigate()
  const [password, setPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [token, setToken] = useState('')
  const [errors, setErrors] = useState<PasswordErrors & { setupToken?: string }>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submitting) {
      return
    }
    const nextErrors = validateNewPassword(password, confirmation) as PasswordErrors & {
      setupToken?: string
    }
    if (!token.trim()) {
      nextErrors.setupToken = 'Enter the setup token from the DockUp data directory.'
    }
    setErrors(nextErrors)
    setFormError(null)
    if (Object.keys(nextErrors).length > 0) {
      return
    }

    setSubmitting(true)
    try {
      await setupPassword(password, token.trim())
      navigate('/containers', { replace: true })
    } catch (cause) {
      if (cause instanceof ApiError) {
        if (cause.code === 'already_setup') {
          await refresh()
          navigate('/login', { replace: true })
          return
        }
        if (cause.fields) {
          setErrors({
            password: cause.fields.password,
            confirmation: cause.fields.confirmation,
            setupToken: cause.fields.setupToken,
          })
        }
        setFormError(cause.message)
      } else {
        setFormError('Could not create the password. Try again.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AuthLayout
      title="Create your admin password"
      subtitle="DockUp is private to this NAS. Set the password you will use to manage container updates."
      version={session?.version ?? ''}
      demo={session?.demo ?? false}
    >
      <form className="du-form" onSubmit={(event) => void submit(event)} noValidate>
        {formError ? (
          <p className="du-form__error" role="alert">
            {formError}
          </p>
        ) : null}
        <TextField
          label="Setup token"
          value={token}
          autoComplete="off"
          spellCheck={false}
          placeholder="Token from the DockUp data directory"
          hint="Read /var/packages/dockup/var/setup.token on the NAS (or the data directory in development)."
          error={errors.setupToken}
          onChange={(event) => setToken(event.target.value)}
        />
        <PasswordField
          label="Password"
          value={password}
          autoComplete="new-password"
          autoFocus
          hint="At least 10 characters."
          error={errors.password}
          onChange={(event) => setPassword(event.target.value)}
        />
        <PasswordField
          label="Confirm password"
          value={confirmation}
          autoComplete="new-password"
          error={errors.confirmation}
          onChange={(event) => setConfirmation(event.target.value)}
        />
        <Button type="submit" className="du-form__submit" loading={submitting}>
          Create password
        </Button>
        <p className="du-form__note">
          There is no DSM single sign-on for DockUp. Keep this password safe; it protects every
          update action.
        </p>
      </form>
    </AuthLayout>
  )
}
