package notify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const dsmCategory = "SYNO.SDS.DockUp"

// ExecFunc runs one command and returns its error.
type ExecFunc func(ctx context.Context, name string, args ...string) error

var dsmCandidates = []string{
	"/usr/syno/bin/synodsmnotify",
	"/usr/syno/sbin/synodsmnotify",
}

func defaultLookPath(name string) (string, error) {
	return exec.LookPath(name)
}

func execCommand(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, truncateRunes(msg, 300))
		}
		return err
	}
	return nil
}

func (d *Dispatcher) sendDSM(ctx context.Context, msg Message) error {
	path, err := d.resolveDSM()
	if err != nil {
		return err
	}
	args := []string{"-c", dsmCategory, "-t", msg.Title, "@administrators", msg.Body}
	if err := d.exec(ctx, path, args...); err != nil {
		return fmt.Errorf("synodsmnotify failed: %w", err)
	}
	return nil
}

func (d *Dispatcher) resolveDSM() (string, error) {
	if d.dsmPath != "" {
		return d.dsmPath, nil
	}
	for _, candidate := range dsmCandidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	if path, err := d.lookPath("synodsmnotify"); err == nil && path != "" {
		return path, nil
	}
	return "", errors.New("synodsmnotify is not available")
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "..."
}
