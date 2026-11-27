import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'

import { api, ApiError } from '../api/client'
import type { FieldErrors, Overview, Settings } from '../api/types'
import { useAuth } from '../app/AuthProvider'
import { useToast } from '../app/ToastProvider'
import { Button } from '../components/Button'
import { Spinner } from '../components/Spinner'
import { AboutSection } from '../components/settings/AboutSection'
import { NotificationsSection } from '../components/settings/NotificationsSection'
import { RegistriesSection } from '../components/settings/RegistriesSection'
import { ScheduleSection } from '../components/settings/ScheduleSection'
import { SecuritySection } from '../components/settings/SecuritySection'
import {
  SETTINGS_TABS,
  cloneSettings,
  firstErrorTab,
  settingsTabForField,
  validateSettings,
  type SettingsTab,
} from '../lib/settings'

interface LoadState {
  status: 'loading' | 'ready' | 'error'
  overview: Overview | null
  overviewError: string | null
  error: string | null
}

function errorMessage(cause: unknown): string {
  return cause instanceof Error ? cause.message : 'DockUp could not load settings.'
}

export function SettingsScreen() {
  const { session } = useAuth()
  const { toast } = useToast()
  const [load, setLoad] = useState<LoadState>({
    status: 'loading',
    overview: null,
    overviewError: null,
    error: null,
  })
  const [attempt, setAttempt] = useState(0)
  const [form, setForm] = useState<Settings | null>(null)
  const [baseline, setBaseline] = useState<Settings | null>(null)
  const [errors, setErrors] = useState<FieldErrors>({})
  const [tab, setTab] = useState<SettingsTab>('schedule')
  const [saving, setSaving] = useState(false)
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([])

  useEffect(() => {
    let active = true
    Promise.allSettled([api.settings(), api.overview(false)]).then(([settingsResult, overviewResult]) => {
      if (!active) {
        return
      }
      if (settingsResult.status === 'rejected') {
        setLoad({
          status: 'error',
          overview: null,
          overviewError: null,
          error: errorMessage(settingsResult.reason),
        })
        return
      }
      const next = cloneSettings(settingsResult.value)
      setForm(next)
      setBaseline(cloneSettings(next))
      setLoad({
        status: 'ready',
        overview: overviewResult.status === 'fulfilled' ? overviewResult.value : null,
        overviewError:
          overviewResult.status === 'rejected' ? errorMessage(overviewResult.reason) : null,
        error: null,
      })
    })
    return () => {
      active = false
    }
  }, [attempt])

  const refreshOverview = useCallback(async () => {
    try {
      const next = await api.overview(false)
      setLoad((current) =>
        current.status === 'ready'
          ? { ...current, overview: next, overviewError: null }
          : current,
      )
    } catch (cause) {
      setLoad((current) =>
        current.status === 'ready'
          ? { ...current, overviewError: errorMessage(cause) }
          : current,
      )
    }
  }, [])

  const dirty = useMemo(
    () => Boolean(form && baseline && JSON.stringify(form) !== JSON.stringify(baseline)),
    [baseline, form],
  )

  const updateSettings = useCallback((next: Settings) => {
    setForm(next)
    setErrors({})
  }, [])

  const discard = () => {
    if (!baseline) {
      return
    }
    setForm(cloneSettings(baseline))
    setErrors({})
    toast({ title: 'Changes discarded', tone: 'info' })
  }

  const persist = useCallback(
    async (showSuccessToast = true): Promise<boolean> => {
      if (!form) {
        return false
      }
      const validation = validateSettings(form)
      if (Object.keys(validation).length > 0) {
        setErrors(validation)
        const nextTab = firstErrorTab(validation)
        if (nextTab) {
          setTab(nextTab)
        }
        toast({ title: 'Check the highlighted settings', tone: 'error' })
        return false
      }

      setSaving(true)
      try {
        const saved = await api.saveSettings(form)
        const next = cloneSettings(saved)
        setForm(next)
        setBaseline(cloneSettings(next))
        setErrors({})
        if (showSuccessToast) {
          toast({ title: 'Settings saved', tone: 'success' })
        }
        void refreshOverview()
        return true
      } catch (cause) {
        if (cause instanceof ApiError && cause.fields) {
          setErrors(cause.fields)
          const first = Object.keys(cause.fields)[0]
          if (first) {
            setTab(settingsTabForField(first))
          }
          toast({
            title: 'Check the highlighted settings',
            message: 'Nothing was saved.',
            tone: 'error',
          })
        } else {
          toast({
            title: 'Could not save settings',
            message: errorMessage(cause),
            tone: 'error',
          })
        }
        return false
      } finally {
        setSaving(false)
      }
    },
    [form, refreshOverview, toast],
  )

  const testNotification = useCallback(
    async (channel: 'dsm' | 'telegram' | 'webhook'): Promise<boolean> => {
      if (dirty) {
        const saved = await persist(false)
        if (!saved) {
          return false
        }
      }
      try {
        await api.testNotification(channel)
        toast({ title: 'Test message sent', tone: 'success' })
        return true
      } catch (cause) {
        toast({
          title: 'Test message failed',
          message: errorMessage(cause),
          tone: 'error',
        })
        return false
      } finally {
        void refreshOverview()
      }
    },
    [dirty, persist, refreshOverview, toast],
  )

  const focusTab = (index: number) => {
    const next = SETTINGS_TABS[index]
    if (!next) {
      return
    }
    setTab(next.id)
    tabRefs.current[index]?.focus()
  }

  const onTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    switch (event.key) {
      case 'ArrowRight':
        event.preventDefault()
        focusTab((index + 1) % SETTINGS_TABS.length)
        break
      case 'ArrowLeft':
        event.preventDefault()
        focusTab((index - 1 + SETTINGS_TABS.length) % SETTINGS_TABS.length)
        break
      case 'Home':
        event.preventDefault()
        focusTab(0)
        break
      case 'End':
        event.preventDefault()
        focusTab(SETTINGS_TABS.length - 1)
        break
      default:
        break
    }
  }

  if (load.status === 'loading') {
    return (
      <div className="du-page">
        <div className="du-settings-loading" role="status">
          <Spinner />
          <span>Loading settings…</span>
        </div>
      </div>
    )
  }

  if (load.status === 'error') {
    return (
      <div className="du-page">
        <section className="du-error-state" role="alert">
          <h1>Cannot load settings</h1>
          <p>{load.error}</p>
          <Button
            type="button"
            onClick={() => {
              setLoad({ status: 'loading', overview: null, overviewError: null, error: null })
              setAttempt((value) => value + 1)
            }}
          >
            Try again
          </Button>
        </section>
      </div>
    )
  }

  if (!form || !baseline) {
    return null
  }

  return (
    <div className="du-page">
      <header className="du-page__header du-settings-header">
        <div>
          <p className="du-eyebrow">System</p>
          <h1 className="du-page__title">Settings</h1>
          <p className="du-page__subtitle">
            Schedule, notifications, registries and access for this DockUp installation.
          </p>
        </div>
        <div className="du-settings-savebar">
          <span className={dirty ? 'du-settings-savebar__state' : 'du-settings-savebar__state du-settings-savebar__state--saved'}>
            {dirty ? 'Unsaved changes' : 'All changes saved'}
          </span>
          <Button
            type="button"
            variant="secondary"
            disabled={!dirty || saving}
            onClick={discard}
          >
            Discard
          </Button>
          <Button
            type="button"
            loading={saving}
            disabled={!dirty || saving}
            onClick={() => void persist()}
          >
            Save changes
          </Button>
        </div>
      </header>

      {load.overviewError ? (
        <div className="du-alert" role="status">
          <span>Runtime status is unavailable; previews and channel statuses may be stale.</span>
          <Button type="button" variant="secondary" size="sm" onClick={() => void refreshOverview()}>
            Retry
          </Button>
        </div>
      ) : null}

      <div className="du-settings-tabs" role="tablist" aria-label="Settings sections">
        {SETTINGS_TABS.map((item, index) => (
          <button
            key={item.id}
            ref={(element) => {
              tabRefs.current[index] = element
            }}
            id={`settings-tab-${item.id}`}
            type="button"
            role="tab"
            className={
              tab === item.id
                ? 'du-settings-tabs__tab du-settings-tabs__tab--active'
                : 'du-settings-tabs__tab'
            }
            aria-selected={tab === item.id}
            aria-controls={`settings-panel-${item.id}`}
            tabIndex={tab === item.id ? 0 : -1}
            onClick={() => setTab(item.id)}
            onKeyDown={(event) => onTabKeyDown(event, index)}
          >
            {item.label}
          </button>
        ))}
      </div>

      {SETTINGS_TABS.map((item) => (
        <div
          key={item.id}
          id={`settings-panel-${item.id}`}
          role="tabpanel"
          aria-labelledby={`settings-tab-${item.id}`}
          tabIndex={tab === item.id ? 0 : -1}
          hidden={tab !== item.id}
          className="du-settings-panel"
        >
          {item.id === 'schedule' ? (
            <ScheduleSection
              settings={form}
              overview={load.overview}
              errors={errors}
              dirty={dirty}
              onChange={updateSettings}
            />
          ) : null}
          {item.id === 'notifications' ? (
            <NotificationsSection
              settings={form}
              overview={load.overview}
              errors={errors}
              onChange={updateSettings}
              onTest={testNotification}
            />
          ) : null}
          {item.id === 'registries' ? (
            <RegistriesSection
              settings={form}
              savedRegistries={baseline.registries}
              errors={errors}
              onChange={updateSettings}
            />
          ) : null}
          {item.id === 'security' ? <SecuritySection /> : null}
          {item.id === 'about' ? (
            <AboutSection
              overview={load.overview}
              overviewError={load.overviewError}
              session={session}
            />
          ) : null}
        </div>
      ))}
    </div>
  )
}
