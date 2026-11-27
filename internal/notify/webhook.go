package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/maxim/dockup/internal/model"
)

type webhookPayload struct {
	Event      string   `json:"event"`
	Title      string   `json:"title"`
	Message    string   `json:"message"`
	Timestamp  string   `json:"timestamp"`
	Containers []string `json:"containers"`
}

func (d *Dispatcher) sendWebhook(ctx context.Context, cfg model.WebhookChannel, msg Message) error {
	rawURL := strings.TrimSpace(cfg.URL)
	if rawURL == "" {
		return fmt.Errorf("webhook URL is not configured")
	}
	containers := msg.Containers
	if containers == nil {
		containers = []string{}
	}
	payload, err := json.Marshal(webhookPayload{
		Event:      string(msg.Event),
		Title:      msg.Title,
		Message:    msg.Body,
		Timestamp:  msg.At.Format(time.RFC3339),
		Containers: containers,
	})
	if err != nil {
		return fmt.Errorf("encode webhook payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create webhook request: %s", redactWebhook(err.Error(), rawURL, cfg.Secret))
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Secret != "" {
		req.Header.Set("X-DockUp-Secret", cfg.Secret)
	}

	client := *d.client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %s", redactWebhook(err.Error(), rawURL, cfg.Secret))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %s", resp.Status)
	}
	return nil
}

func redactWebhook(message, rawURL, secret string) string {
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" {
		safe := parsed.Scheme + "://" + parsed.Host
		message = strings.ReplaceAll(message, rawURL, safe)
		if parsed.RawQuery != "" {
			message = strings.ReplaceAll(message, parsed.RawQuery, "***")
		}
		if parsed.User != nil {
			message = strings.ReplaceAll(message, parsed.User.String(), "***")
		}
	}
	return redact(message, rawURL, secret)
}
