package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/maxim/dockup/internal/model"
)

// Channel names.
const (
	ChannelDSM      = "dsm"
	ChannelTelegram = "telegram"
	ChannelWebhook  = "webhook"
)

const requestTimeout = 15 * time.Second

// ChannelStatus is the outcome of the last delivery attempt on a channel.
type ChannelStatus struct {
	Channel     string    `json:"channel"`
	OK          bool      `json:"ok"`
	Error       string    `json:"error,omitempty"`
	LastAttempt time.Time `json:"lastAttempt"`
}

// SettingsSource returns the current settings.
type SettingsSource func() (model.Settings, error)

// Dispatcher delivers notifications to every enabled channel.
type Dispatcher struct {
	settings     SettingsSource
	log          *slog.Logger
	client       *http.Client
	exec         ExecFunc
	lookPath     func(string) (string, error)
	dsmPath      string
	telegramBase string
	now          func() time.Time

	mu       sync.Mutex
	statuses map[string]ChannelStatus
}

// Option customizes a Dispatcher.
type Option func(*Dispatcher)

// New creates a notification dispatcher.
func New(settings SettingsSource, logger *slog.Logger, opts ...Option) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	d := &Dispatcher{
		settings:     settings,
		log:          logger,
		client:       newHTTPClient(),
		exec:         execCommand,
		lookPath:     defaultLookPath,
		telegramBase: defaultTelegramBase,
		now:          time.Now,
		statuses:     map[string]ChannelStatus{},
	}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

// WithHTTPClient overrides the HTTP client used by Telegram and webhook.
func WithHTTPClient(client *http.Client) Option {
	return func(d *Dispatcher) {
		if client != nil {
			d.client = client
		}
	}
}

// WithExec overrides command execution for DSM notifications.
func WithExec(exec ExecFunc) Option {
	return func(d *Dispatcher) {
		if exec != nil {
			d.exec = exec
		}
	}
}

// WithLookPath overrides command lookup for DSM notifications.
func WithLookPath(lookPath func(string) (string, error)) Option {
	return func(d *Dispatcher) {
		if lookPath != nil {
			d.lookPath = lookPath
		}
	}
}

// WithDSMPath forces the synodsmnotify path.
func WithDSMPath(path string) Option {
	return func(d *Dispatcher) {
		d.dsmPath = path
	}
}

// WithTelegramBaseURL overrides the Telegram API base URL.
func WithTelegramBaseURL(base string) Option {
	return func(d *Dispatcher) {
		if base != "" {
			d.telegramBase = base
		}
	}
}

// WithNow overrides the clock used for channel statuses.
func WithNow(now func() time.Time) Option {
	return func(d *Dispatcher) {
		if now != nil {
			d.now = now
		}
	}
}

// Notify sends the event to all enabled channels. Delivery errors are logged
// and recorded in channel status; they are never returned.
func (d *Dispatcher) Notify(ctx context.Context, event Event) {
	settings, err := d.settings()
	if err != nil {
		d.log.Error("load notification settings", "error", err)
		return
	}
	if !eventEnabled(settings.Notifications.Events, event.Type) {
		return
	}

	msg := Format(event)
	notifications := settings.Notifications
	if notifications.DSM.Enabled {
		d.deliver(ctx, ChannelDSM, func(ctx context.Context) error {
			return d.sendDSM(ctx, msg)
		})
	}
	if notifications.Telegram.Enabled {
		d.deliver(ctx, ChannelTelegram, func(ctx context.Context) error {
			return d.sendTelegram(ctx, notifications.Telegram, msg)
		})
	}
	if notifications.Webhook.Enabled {
		d.deliver(ctx, ChannelWebhook, func(ctx context.Context) error {
			return d.sendWebhook(ctx, notifications.Webhook, msg)
		})
	}
}

// Test sends a test message through one channel regardless of its enabled
// toggle. Configuration values are still required.
func (d *Dispatcher) Test(ctx context.Context, channel string) error {
	settings, err := d.settings()
	if err != nil {
		return err
	}
	msg := Format(Event{Type: EventTest, At: d.now()})
	notifications := settings.Notifications

	var send func(context.Context) error
	switch channel {
	case ChannelDSM:
		send = func(ctx context.Context) error { return d.sendDSM(ctx, msg) }
	case ChannelTelegram:
		send = func(ctx context.Context) error { return d.sendTelegram(ctx, notifications.Telegram, msg) }
	case ChannelWebhook:
		send = func(ctx context.Context) error { return d.sendWebhook(ctx, notifications.Webhook, msg) }
	default:
		return fmt.Errorf("unknown notification channel %q", channel)
	}
	return d.deliver(ctx, channel, send)
}

// Status returns the last delivery status per channel.
func (d *Dispatcher) Status() map[string]ChannelStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]ChannelStatus, len(d.statuses))
	for key, value := range d.statuses {
		out[key] = value
	}
	return out
}

// DSMAvailable reports whether synodsmnotify can be found.
func (d *Dispatcher) DSMAvailable() bool {
	_, err := d.resolveDSM()
	return err == nil
}

func (d *Dispatcher) deliver(ctx context.Context, channel string, send func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	err := send(ctx)
	d.record(channel, err)
	if err != nil {
		d.log.Warn("notification delivery failed", "channel", channel, "error", err)
	}
	return err
}

func (d *Dispatcher) record(channel string, err error) {
	status := ChannelStatus{
		Channel:     channel,
		OK:          err == nil,
		LastAttempt: d.now(),
	}
	if err != nil {
		status.Error = err.Error()
	}
	d.mu.Lock()
	d.statuses[channel] = status
	d.mu.Unlock()
}

func eventEnabled(events model.NotificationEvents, event EventType) bool {
	switch event {
	case EventUpdateInstalled:
		return events.Installed
	case EventUpdateFailed:
		return events.Failures
	case EventCheckError:
		return events.CheckErrors
	default:
		return true
	}
}
