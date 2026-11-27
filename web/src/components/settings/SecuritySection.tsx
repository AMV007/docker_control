import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'

import { api, ApiError } from '../../api/client'
import { useAuth } from '../../app/AuthProvider'
import { useToast } from '../../app/ToastProvider'
import { Button } from '../Button'
import { Dialog } from '../Dialog'
import { PasswordField } from '../PasswordField'

type PasswordErrors = Partial<Record<'currentPassword' | 'newPassword' | 'confirmPassword', string>>

export function SecuritySection() {
  const { logout } = useAuth()
  const { toast } = useToast()
  const navigate = useNavigate()
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [errors, setErrors] = useState<PasswordErrors>({})
  const [saving, setSaving] = useState(false)
  const [logoutOpen, setLogoutOpen] = useState(false)
  const [loggingOut, setLoggingOut] = useState(false)

  const changePassword = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const nextErrors: PasswordErrors = {}
    if (!currentPassword) {
      nextErrors.currentPassword = 'Enter the current password.'
    }
    if ([...newPassword].length < 10) {
      nextErrors.newPassword = 'Use at least 10 characters.'
    } else if (new TextEncoder().encode(newPassword).length > 72) {
      nextErrors.newPassword = 'Use at most 72 bytes.'
    }
    if (confirmPassword !== newPassword) {
      nextErrors.confirmPassword = 'Passwords do not match.'
    }
    if (Object.keys(nextErrors).length > 0) {
      setErrors(nextErrors)
      return
    }

    setErrors({})
    setSaving(true)
    try {
      await api.changePassword(currentPassword, newPassword)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
      toast({
        title: 'Password changed',
        message: 'Other sessions were signed out. This browser stays signed in.',
        tone: 'success',
      })
    } catch (cause) {
      if (cause instanceof ApiError && cause.fields) {
        setErrors({
          currentPassword: cause.fields.currentPassword,
          newPassword: cause.fields.newPassword,
        })
      } else {
        toast({
          title: 'Could not change password',
          message: cause instanceof Error ? cause.message : 'Try again.',
          tone: 'error',
        })
      }
    } finally {
      setSaving(false)
    }
  }

  const logoutEverywhere = async () => {
    setLoggingOut(true)
    try {
      await logout()
      toast({ title: 'Signed out everywhere', tone: 'success' })
      setLogoutOpen(false)
      navigate('/login', { replace: true })
    } catch (cause) {
      toast({
        title: 'Could not sign out',
        message: cause instanceof Error ? cause.message : 'Try again.',
        tone: 'error',
      })
    } finally {
      setLoggingOut(false)
    }
  }

  return (
    <div className="du-settings-section">
      <section className="du-settings-block" aria-labelledby="security-password">
        <div className="du-settings-block__head">
          <div>
            <h2 id="security-password">Change password</h2>
            <p>Changing the password invalidates every existing DockUp session.</p>
          </div>
        </div>
        <form className="du-settings-form" onSubmit={(event) => void changePassword(event)}>
          <PasswordField
            label="Current password"
            value={currentPassword}
            error={errors.currentPassword}
            autoComplete="current-password"
            onChange={(event) => {
              setCurrentPassword(event.target.value)
              setErrors((current) => ({ ...current, currentPassword: undefined }))
            }}
          />
          <div className="du-settings-grid">
            <PasswordField
              label="New password"
              value={newPassword}
              error={errors.newPassword}
              hint="At least 10 characters, at most 72 bytes."
              autoComplete="new-password"
              onChange={(event) => {
                setNewPassword(event.target.value)
                setErrors((current) => ({ ...current, newPassword: undefined }))
              }}
            />
            <PasswordField
              label="Confirm new password"
              value={confirmPassword}
              error={errors.confirmPassword}
              autoComplete="new-password"
              onChange={(event) => {
                setConfirmPassword(event.target.value)
                setErrors((current) => ({ ...current, confirmPassword: undefined }))
              }}
            />
          </div>
          <div className="du-settings-actions-row">
            <Button type="submit" loading={saving} disabled={saving}>
              Change password
            </Button>
          </div>
        </form>
      </section>

      <section className="du-settings-block" aria-labelledby="security-sessions">
        <div className="du-settings-block__head">
          <div>
            <h2 id="security-sessions">Sessions</h2>
            <p>DockUp uses one admin account. Sign out every browser using it.</p>
          </div>
        </div>
        <div className="du-settings-actions-row">
          <Button type="button" variant="secondary" onClick={() => setLogoutOpen(true)}>
            Log out everywhere
          </Button>
        </div>
      </section>

      <Dialog
        open={logoutOpen}
        title="Log out all sessions?"
        onClose={() => setLogoutOpen(false)}
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setLogoutOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="danger"
              loading={loggingOut}
              disabled={loggingOut}
              onClick={() => void logoutEverywhere()}
            >
              Log out everywhere
            </Button>
          </>
        }
      >
        <p>
          Every browser signed in to DockUp will be signed out. You will need the admin password
          to sign in again.
        </p>
      </Dialog>
    </div>
  )
}
