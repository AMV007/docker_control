package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const setupTokenBytes = 32

// SetupToken is a one-time secret that proves the first-run setup request
// comes from someone with local access to the DockUp data directory.
type SetupToken struct {
	path  string
	mu    sync.RWMutex
	value string
}

// EnsureSetupToken loads the setup token or creates a new one. If the admin
// password already exists, any stale token file is removed.
func EnsureSetupToken(path string, passwordExists bool) (*SetupToken, error) {
	if path == "" {
		return nil, fmt.Errorf("setup token path is required")
	}
	token := &SetupToken{path: path}
	if passwordExists {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("remove setup token: %w", err)
		}
		return token, nil
	}

	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		value := strings.TrimSpace(string(raw))
		if validSetupToken(value) {
			if err := os.Chmod(path, 0o600); err != nil {
				return nil, fmt.Errorf("secure setup token: %w", err)
			}
			token.value = value
			return token, nil
		}
	case os.IsNotExist(err):
	default:
		return nil, fmt.Errorf("read setup token: %w", err)
	}

	value, err := newSetupToken()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create setup token directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("write setup token: %w", err)
	}
	token.value = value
	return token, nil
}

// Verify reports whether candidate matches the active setup token.
func (t *SetupToken) Verify(candidate string) bool {
	if t == nil {
		return false
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.value == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(candidate)), []byte(t.value)) == 1
}

// Clear removes the token from memory and disk.
func (t *SetupToken) Clear() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	t.value = ""
	err := os.Remove(t.path)
	t.mu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove setup token: %w", err)
	}
	return nil
}

// Path returns the token file path for installer logs and diagnostics.
func (t *SetupToken) Path() string {
	if t == nil {
		return ""
	}
	return t.path
}

func newSetupToken() (string, error) {
	raw := make([]byte, setupTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate setup token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func validSetupToken(value string) bool {
	if len(value) != setupTokenBytes*2 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == setupTokenBytes
}
