import { useState } from 'react'

import { api } from '../../api/client'
import type {
  FieldErrors,
  RegistryCredential,
  RegistryTestResponse,
  Settings,
} from '../../api/types'
import { Button } from '../Button'
import { PasswordField } from '../PasswordField'
import { TextField } from '../TextField'
import { useToast } from '../../app/ToastProvider'

interface RegistriesSectionProps {
  settings: Settings
  savedRegistries: RegistryCredential[]
  errors: FieldErrors
  onChange: (settings: Settings) => void
}

interface AddForm {
  host: string
  username: string
  password: string
}

const EMPTY_FORM: AddForm = { host: '', username: '', password: '' }
const SECRET_MASK = '********'

function credentialKey(credential: Pick<RegistryCredential, 'host' | 'username'>): string {
  return `${credential.host}\u0000${credential.username}`
}

function normalizeRegistryHost(host: string): string {
  const normalized = host.trim().toLowerCase()
  if (['docker.io', 'index.docker.io', 'registry-1.docker.io'].includes(normalized)) {
    return 'docker.io'
  }
  return normalized
}

function imageRegistryHost(image: string): string {
  const reference = image.trim().split('@')[0] ?? ''
  const parts = reference.split('/')
  if (parts.length === 1) {
    return 'docker.io'
  }
  const first = parts[0] ?? ''
  if (first === 'localhost' || first.includes('.') || first.includes(':')) {
    return normalizeRegistryHost(first)
  }
  return 'docker.io'
}

function errorMessage(cause: unknown): string {
  return cause instanceof Error ? cause.message : 'Registry test failed.'
}

export function RegistriesSection({
  settings,
  savedRegistries,
  errors,
  onChange,
}: RegistriesSectionProps) {
  const { toast } = useToast()
  const [form, setForm] = useState<AddForm>(EMPTY_FORM)
  const [formErrors, setFormErrors] = useState<Partial<Record<keyof AddForm, string>>>({})
  const [testImage, setTestImage] = useState('')
  const [testImageError, setTestImageError] = useState('')
  const [testing, setTesting] = useState<string | null>(null)
  const [results, setResults] = useState<Record<string, RegistryTestResponse>>({})
  const savedKeys = new Set(
    savedRegistries.map(
      (credential) => `${credentialKey(credential)}\u0000${credential.password}`,
    ),
  )

  const add = () => {
    const next = {
      host: form.host.trim(),
      username: form.username.trim(),
      password: form.password,
    }
    const nextErrors: Partial<Record<keyof AddForm, string>> = {}
    if (!next.host) {
      nextErrors.host = 'Required.'
    } else if (next.host.includes('://') || next.host.includes('/')) {
      nextErrors.host = 'Use a host without scheme or path.'
    } else if (settings.registries.some((item) => item.host === next.host)) {
      nextErrors.host = 'This registry is already configured.'
    }
    if (!next.username) {
      nextErrors.username = 'Required.'
    }
    if (!next.password.trim()) {
      nextErrors.password = 'Required.'
    }
    if (Object.keys(nextErrors).length > 0) {
      setFormErrors(nextErrors)
      return
    }
    onChange({ ...settings, registries: [...settings.registries, next] })
    setForm(EMPTY_FORM)
    setFormErrors({})
  }

  const remove = (index: number) => {
    onChange({
      ...settings,
      registries: settings.registries.filter((_, itemIndex) => itemIndex !== index),
    })
  }

  const test = async (credential: RegistryCredential) => {
    const image = testImage.trim()
    if (!image) {
      setTestImageError('Enter an image to test.')
      return
    }
    setTestImageError('')
    const key = credentialKey(credential)
    const imageHost = imageRegistryHost(image)
    const credentialHost = normalizeRegistryHost(credential.host)
    if (imageHost !== credentialHost) {
      const result: RegistryTestResponse = {
        ok: false,
        status: 'error',
        error: `Image host ${imageHost} does not match ${credentialHost}.`,
      }
      setResults((current) => ({ ...current, [key]: result }))
      toast({ title: 'Registry test failed', message: result.error, tone: 'error' })
      return
    }
    setTesting(key)
    try {
      const saved = savedKeys.has(`${key}\u0000${credential.password}`)
      const result = await api.testRegistry(
        saved
          ? { image }
          : {
              image,
              host: credential.host,
              username: credential.username,
              password: credential.password,
            },
      )
      setResults((current) => ({ ...current, [key]: result }))
      toast({
        title: result.ok ? 'Registry reachable' : 'Registry test failed',
        message: result.ok ? result.remoteDigest || result.status : result.error || result.status,
        tone: result.ok ? 'success' : 'error',
      })
    } catch (cause) {
      const result: RegistryTestResponse = {
        ok: false,
        status: 'error',
        error: errorMessage(cause),
      }
      setResults((current) => ({ ...current, [key]: result }))
      toast({ title: 'Registry test failed', message: result.error, tone: 'error' })
    } finally {
      setTesting(null)
    }
  }

  return (
    <div className="du-settings-section">
      <section className="du-settings-block" aria-labelledby="registries-list">
        <div className="du-settings-block__head">
          <div>
            <h2 id="registries-list">Registry credentials</h2>
            <p>
              Basic auth for private registries. Docker Hub official images work anonymously.
            </p>
          </div>
        </div>

        {settings.registries.length === 0 ? (
          <div className="du-settings-empty">No private registries configured.</div>
        ) : (
          <ul className="du-settings-registries">
            {settings.registries.map((credential, index) => {
              const key = credentialKey(credential)
              const result = results[key]
              const credentialErrors = {
                host: errors[`registries[${index}].host`],
                username: errors[`registries[${index}].username`],
                password: errors[`registries[${index}].password`],
              }
              return (
                <li className="du-settings-registry" key={`${key}-${index}`}>
                  <div className="du-settings-registry__main">
                    <div>
                      <strong>{credential.host}</strong>
                      <span>{credential.username}</span>
                      <code>{credential.password ? SECRET_MASK : '—'}</code>
                    </div>
                    <div className="du-settings-registry__actions">
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        loading={testing === key}
                        disabled={testing !== null}
                        onClick={() => void test(credential)}
                      >
                        Test
                      </Button>
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() => remove(index)}
                      >
                        Remove
                      </Button>
                    </div>
                  </div>
                  {credentialErrors.host || credentialErrors.username || credentialErrors.password ? (
                    <p className="du-field__error" role="alert">
                      {credentialErrors.host || credentialErrors.username || credentialErrors.password}
                    </p>
                  ) : null}
                  {result ? (
                    <p
                      className={
                        result.ok
                          ? 'du-settings-test-result'
                          : 'du-settings-test-result du-settings-test-result--error'
                      }
                    >
                      {result.ok
                        ? `Reachable · ${result.status}${result.remoteDigest ? ` · ${result.remoteDigest}` : ''}`
                        : result.error || result.status}
                    </p>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}

        <div className="du-settings-test-image">
          <TextField
            label="Test image"
            value={testImage}
            error={testImageError}
            hint="Required for testing. The image host must match the credential host, for example registry.example.com/team/app:latest."
            placeholder="registry.example.com/team/app:latest"
            onChange={(event) => {
              setTestImage(event.target.value)
              setTestImageError('')
            }}
          />
        </div>
      </section>

      <section className="du-settings-block" aria-labelledby="registries-add">
        <div className="du-settings-block__head">
          <div>
            <h2 id="registries-add">Add registry</h2>
            <p>Credentials are stored in the DockUp database and never returned unmasked.</p>
          </div>
        </div>
        <div className="du-settings-grid du-settings-grid--three">
          <TextField
            label="Registry host"
            value={form.host}
            error={formErrors.host}
            placeholder="registry.example.com"
            onChange={(event) => {
              setForm((current) => ({ ...current, host: event.target.value }))
              setFormErrors((current) => ({ ...current, host: undefined }))
            }}
          />
          <TextField
            label="Username"
            value={form.username}
            error={formErrors.username}
            autoComplete="username"
            onChange={(event) => {
              setForm((current) => ({ ...current, username: event.target.value }))
              setFormErrors((current) => ({ ...current, username: undefined }))
            }}
          />
          <PasswordField
            label="Password"
            value={form.password}
            error={formErrors.password}
            autoComplete="new-password"
            onChange={(event) => {
              setForm((current) => ({ ...current, password: event.target.value }))
              setFormErrors((current) => ({ ...current, password: undefined }))
            }}
          />
        </div>
        <div className="du-settings-actions-row">
          <Button type="button" onClick={add}>
            Add registry
          </Button>
        </div>
      </section>
    </div>
  )
}
