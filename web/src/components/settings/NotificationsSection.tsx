import { useState } from 'react'

import type { ChannelStatus, FieldErrors, Overview, Settings } from '../../api/types'
import { Badge } from '../Badge'
import { Button } from '../Button'
import { PasswordField } from '../PasswordField'
import { TextField } from '../TextField'
import { Toggle } from '../Toggle'
import { relativeTime } from '../../lib/format'

type Channel = 'dsm' | 'telegram' | 'webhook'

interface NotificationsSectionProps {
  settings: Settings
  overview: Overview | null
  errors: FieldErrors
  onChange: (settings: Settings) => void
  onTest: (channel: Channel) => Promise<boolean>
}

function ChannelStatusNote({
  status,
  unavailable,
}: {
  status?: ChannelStatus
  unavailable: boolean
}) {
  if (unavailable) {
    return <p className="du-settings-note">Delivery status is unavailable.</p>
  }
  if (!status) {
    return <p className="du-settings-note">No deliveries yet.</p>
  }
  return (
    <p className={status.ok ? 'du-settings-note' : 'du-settings-note du-settings-note--error'}>
      <Badge tone={status.ok ? 'success' : 'danger'}>{status.ok ? 'Delivered' : 'Failed'}</Badge>{' '}
      <span title={status.lastAttempt}>{relativeTime(status.lastAttempt)}</span>
      {status.error ? ` · ${status.error}` : null}
    </p>
  )
}

export function NotificationsSection({
  settings,
  overview,
  errors,
  onChange,
  onTest,
}: NotificationsSectionProps) {
  const [testing, setTesting] = useState<Channel | null>(null)
  const notifications = settings.notifications
  const patch = (patchValue: Partial<Settings['notifications']>) => {
    onChange({
      ...settings,
      notifications: { ...notifications, ...patchValue },
    })
  }
  const patchTelegram = (patchValue: Partial<Settings['notifications']['telegram']>) => {
    patch({ telegram: { ...notifications.telegram, ...patchValue } })
  }
  const patchWebhook = (patchValue: Partial<Settings['notifications']['webhook']>) => {
    patch({ webhook: { ...notifications.webhook, ...patchValue } })
  }
  const patchEvents = (patchValue: Partial<Settings['notifications']['events']>) => {
    patch({ events: { ...notifications.events, ...patchValue } })
  }

  const test = async (channel: Channel) => {
    setTesting(channel)
    try {
      await onTest(channel)
    } finally {
      setTesting(null)
    }
  }

  const dsmUnavailable = Boolean(overview && !overview.dsmAvailable)
  const dsmHint = overview
    ? overview.dsmAvailable
      ? 'synodsmnotify is available on this NAS.'
      : 'synodsmnotify was not found on this NAS. Updates still work; DSM delivery will fail.'
    : 'DSM availability could not be loaded.'

  return (
    <div className="du-settings-section">
      <section className="du-settings-block" aria-labelledby="notifications-dsm">
        <div className="du-settings-block__head">
          <div>
            <h2 id="notifications-dsm">DSM notifications</h2>
            <p>Send run summaries through the Synology notification center.</p>
          </div>
          <Toggle
            checked={notifications.dsm.enabled}
            onChange={(enabled) => patch({ dsm: { ...notifications.dsm, enabled } })}
            label="Enable DSM"
            ariaLabel="Enable DSM notifications"
            disabled={dsmUnavailable && !notifications.dsm.enabled}
          />
        </div>
        <p className={dsmUnavailable ? 'du-settings-note du-settings-note--error' : 'du-settings-note'}>
          {dsmHint}
        </p>
        <div className="du-settings-actions-row">
          <Button
            type="button"
            variant="secondary"
            loading={testing === 'dsm'}
            disabled={testing !== null || dsmUnavailable}
            title={dsmUnavailable ? dsmHint : undefined}
            onClick={() => void test('dsm')}
          >
            Send test
          </Button>
          <ChannelStatusNote
            status={overview?.notifications?.dsm}
            unavailable={!overview}
          />
        </div>
      </section>

      <section className="du-settings-block" aria-labelledby="notifications-telegram">
        <div className="du-settings-block__head">
          <div>
            <h2 id="notifications-telegram">Telegram</h2>
            <p>Deliver summaries through a Telegram bot.</p>
          </div>
          <Toggle
            checked={notifications.telegram.enabled}
            onChange={(enabled) => patchTelegram({ enabled })}
            label="Enable Telegram"
            ariaLabel="Enable Telegram notifications"
          />
        </div>
        <div className="du-settings-grid">
          <PasswordField
            label="Bot token"
            value={notifications.telegram.token}
            error={errors['notifications.telegram.token']}
            hint="Keep the masked value to use the saved token."
            autoComplete="new-password"
            onChange={(event) => patchTelegram({ token: event.target.value })}
          />
          <TextField
            label="Chat ID"
            value={notifications.telegram.chatId}
            error={errors['notifications.telegram.chatId']}
            hint="Numeric chat ID or @channel name."
            onChange={(event) => patchTelegram({ chatId: event.target.value })}
          />
        </div>
        <div className="du-settings-actions-row">
          <Button
            type="button"
            variant="secondary"
            loading={testing === 'telegram'}
            disabled={testing !== null}
            onClick={() => void test('telegram')}
          >
            Send test
          </Button>
          <ChannelStatusNote
            status={overview?.notifications?.telegram}
            unavailable={!overview}
          />
        </div>
      </section>

      <section className="du-settings-block" aria-labelledby="notifications-webhook">
        <div className="du-settings-block__head">
          <div>
            <h2 id="notifications-webhook">Webhook</h2>
            <p>POST a JSON payload to an HTTP endpoint.</p>
          </div>
          <Toggle
            checked={notifications.webhook.enabled}
            onChange={(enabled) => patchWebhook({ enabled })}
            label="Enable webhook"
            ariaLabel="Enable webhook notifications"
          />
        </div>
        <div className="du-settings-grid">
          <TextField
            label="Webhook URL"
            type="url"
            value={notifications.webhook.url}
            error={errors['notifications.webhook.url']}
            placeholder="https://example.com/dockup"
            onChange={(event) => patchWebhook({ url: event.target.value })}
          />
          <PasswordField
            label="Webhook secret"
            value={notifications.webhook.secret}
            hint="Optional. Sent in X-DockUp-Secret; keep the mask to preserve it."
            autoComplete="new-password"
            onChange={(event) => patchWebhook({ secret: event.target.value })}
          />
        </div>
        <div className="du-settings-actions-row">
          <Button
            type="button"
            variant="secondary"
            loading={testing === 'webhook'}
            disabled={testing !== null}
            onClick={() => void test('webhook')}
          >
            Send test
          </Button>
          <ChannelStatusNote
            status={overview?.notifications?.webhook}
            unavailable={!overview}
          />
        </div>
      </section>

      <section className="du-settings-block" aria-labelledby="notifications-events">
        <div className="du-settings-block__head">
          <div>
            <h2 id="notifications-events">Events</h2>
            <p>Choose which run results are sent to every enabled channel.</p>
          </div>
        </div>
        <div className="du-settings-checks">
          <label className="du-settings-check">
            <input
              type="checkbox"
              checked={notifications.events.installed}
              onChange={(event) => patchEvents({ installed: event.target.checked })}
            />
            Updates installed
          </label>
          <label className="du-settings-check">
            <input
              type="checkbox"
              checked={notifications.events.failures}
              onChange={(event) => patchEvents({ failures: event.target.checked })}
            />
            Failures and rollbacks
          </label>
          <label className="du-settings-check">
            <input
              type="checkbox"
              checked={notifications.events.checkErrors}
              onChange={(event) => patchEvents({ checkErrors: event.target.checked })}
            />
            Check errors
          </label>
        </div>
      </section>
    </div>
  )
}
