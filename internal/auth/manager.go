package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// CookieName is the session cookie name.
const CookieName = "dockup_session"

// DefaultSessionTTL is the session lifetime.
const DefaultSessionTTL = 30 * 24 * time.Hour

const (
	minPasswordRunes = 10
	maxPasswordBytes = 72
	maxTokenLength   = 4096
)

// Errors returned by the auth manager.
var (
	ErrAlreadySetup     = errors.New("admin password is already set")
	ErrNoPassword       = errors.New("admin password is not set")
	ErrInvalidPassword  = errors.New("invalid password")
	ErrInvalidSession   = errors.New("invalid session")
	ErrPasswordTooShort = errors.New("password must be at least 10 characters")
	ErrPasswordTooLong  = errors.New("password must be at most 72 bytes")
)

// RateLimitError reports a blocked login attempt.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many failed login attempts; retry after %s", e.RetryAfter.Round(time.Second))
}

// Store is the persistence slice used by the auth manager.
type Store interface {
	AdminPasswordHash() ([]byte, error)
	CreateAdminPassword(hash []byte) (bool, error)
	SetAdminPassword(hash []byte) error
	SessionSecret() ([]byte, error)
	SessionEpoch() (int64, error)
	BumpSessionEpoch() (int64, error)
}

// Session is an issued login session.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Manager handles password setup, login and signed sessions.
type Manager struct {
	store   Store
	now     func() time.Time
	ttl     time.Duration
	cost    int
	limiter *Limiter
}

// Option customizes a Manager.
type Option func(*Manager)

// New creates an auth manager.
func New(store Store, opts ...Option) *Manager {
	m := &Manager{
		store:   store,
		now:     time.Now,
		ttl:     DefaultSessionTTL,
		cost:    12,
		limiter: NewLimiter(5, time.Minute),
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// WithNow overrides the clock for tests.
func WithNow(now func() time.Time) Option {
	return func(m *Manager) {
		if now != nil {
			m.now = now
		}
	}
}

// WithTTL overrides the session lifetime.
func WithTTL(ttl time.Duration) Option {
	return func(m *Manager) {
		if ttl > 0 {
			m.ttl = ttl
		}
	}
}

// WithBcryptCost overrides the bcrypt cost.
func WithBcryptCost(cost int) Option {
	return func(m *Manager) {
		if cost >= bcrypt.MinCost && cost <= bcrypt.MaxCost {
			m.cost = cost
		}
	}
}

// WithLimiter overrides the login failure limiter.
func WithLimiter(limiter *Limiter) Option {
	return func(m *Manager) {
		if limiter != nil {
			m.limiter = limiter
		}
	}
}

// SessionTTL returns the configured session lifetime.
func (m *Manager) SessionTTL() time.Duration {
	return m.ttl
}

// HasPassword reports whether an admin password exists.
func (m *Manager) HasPassword() (bool, error) {
	hash, err := m.store.AdminPasswordHash()
	if err != nil {
		return false, err
	}
	return len(hash) > 0, nil
}

// EnsureSessionSecret creates the signing key before the first session.
func (m *Manager) EnsureSessionSecret() error {
	_, err := m.store.SessionSecret()
	return err
}

// Setup creates the first admin password and returns a session.
func (m *Manager) Setup(password string) (Session, error) {
	if err := ValidatePassword(password); err != nil {
		return Session{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), m.cost)
	if err != nil {
		return Session{}, fmt.Errorf("hash password: %w", err)
	}
	created, err := m.store.CreateAdminPassword(hash)
	if err != nil {
		return Session{}, fmt.Errorf("store admin password: %w", err)
	}
	if !created {
		return Session{}, ErrAlreadySetup
	}
	return m.issue()
}

// Login verifies the password and returns a new session.
func (m *Manager) Login(key, password string) (Session, error) {
	if key == "" {
		key = "unknown"
	}
	if !m.limiter.Allow(key) {
		return Session{}, &RateLimitError{RetryAfter: m.limiter.RetryAfter(key)}
	}

	hash, err := m.store.AdminPasswordHash()
	if err != nil {
		return Session{}, fmt.Errorf("load admin password: %w", err)
	}
	if len(hash) == 0 {
		return Session{}, ErrNoPassword
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		m.limiter.Fail(key)
		return Session{}, ErrInvalidPassword
	}

	m.limiter.Reset(key)
	return m.issue()
}

// ChangePassword verifies the current password, stores a new one and returns
// a fresh session. Sessions issued with the old epoch become invalid.
func (m *Manager) ChangePassword(current, next string) (Session, error) {
	hash, err := m.store.AdminPasswordHash()
	if err != nil {
		return Session{}, fmt.Errorf("load admin password: %w", err)
	}
	if len(hash) == 0 {
		return Session{}, ErrNoPassword
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(current)) != nil {
		return Session{}, ErrInvalidPassword
	}
	if err := ValidatePassword(next); err != nil {
		return Session{}, err
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), m.cost)
	if err != nil {
		return Session{}, fmt.Errorf("hash password: %w", err)
	}
	if err := m.store.SetAdminPassword(newHash); err != nil {
		return Session{}, fmt.Errorf("store admin password: %w", err)
	}
	return m.issue()
}

// Logout invalidates every existing session.
func (m *Manager) Logout() error {
	_, err := m.store.BumpSessionEpoch()
	return err
}

// Verify checks the signature, epoch and age of a session token.
func (m *Manager) Verify(token string) error {
	if token == "" || len(token) > maxTokenLength {
		return ErrInvalidSession
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return ErrInvalidSession
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ErrInvalidSession
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ErrInvalidSession
	}
	secret, err := m.store.SessionSecret()
	if err != nil {
		return fmt.Errorf("load session secret: %w", err)
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return ErrInvalidSession
	}

	var claims sessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ErrInvalidSession
	}
	epoch, err := m.store.SessionEpoch()
	if err != nil {
		return fmt.Errorf("load session epoch: %w", err)
	}
	if claims.Epoch != epoch {
		return ErrInvalidSession
	}
	now := m.now()
	issued := time.Unix(claims.IssuedAt, 0)
	if issued.After(now.Add(time.Minute)) || now.Sub(issued) > m.ttl {
		return ErrInvalidSession
	}
	return nil
}

// ValidatePassword enforces the password policy.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordRunes {
		return ErrPasswordTooShort
	}
	if len(password) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	return nil
}

type sessionClaims struct {
	Epoch    int64 `json:"e"`
	IssuedAt int64 `json:"iat"`
}

func (m *Manager) issue() (Session, error) {
	secret, err := m.store.SessionSecret()
	if err != nil {
		return Session{}, fmt.Errorf("load session secret: %w", err)
	}
	epoch, err := m.store.SessionEpoch()
	if err != nil {
		return Session{}, fmt.Errorf("load session epoch: %w", err)
	}
	now := m.now()
	payload, err := json.Marshal(sessionClaims{Epoch: epoch, IssuedAt: now.Unix()})
	if err != nil {
		return Session{}, fmt.Errorf("encode session: %w", err)
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	token := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return Session{Token: token, ExpiresAt: now.Add(m.ttl)}, nil
}
