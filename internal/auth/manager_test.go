package auth

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/maxim/dockup/internal/store"
)

func openAuthStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func testClock() (*time.Time, func() time.Time) {
	now := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	return &now, func() time.Time { return now }
}

func newTestManager(s Store) (*Manager, *time.Time) {
	now, clock := testClock()
	limiter := NewLimiter(5, time.Minute, WithLimiterClock(clock))
	return New(s, WithNow(clock), WithBcryptCost(bcrypt.MinCost), WithLimiter(limiter)), now
}

func TestSetupAndLogin(t *testing.T) {
	s := openAuthStore(t)
	m, _ := newTestManager(s)

	has, err := m.HasPassword()
	if err != nil || has {
		t.Fatalf("has password = %v, %v", has, err)
	}
	if _, err := m.Setup("short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("short setup error = %v", err)
	}

	session, err := m.Setup("correct horse battery")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := m.Verify(session.Token); err != nil {
		t.Fatalf("verify setup session: %v", err)
	}
	has, _ = m.HasPassword()
	if !has {
		t.Fatal("password should exist")
	}
	if _, err := m.Setup("another password"); !errors.Is(err, ErrAlreadySetup) {
		t.Fatalf("second setup error = %v", err)
	}

	if _, err := m.Login("127.0.0.1", "wrong password"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("wrong login error = %v", err)
	}
	login, err := m.Login("127.0.0.1", "correct horse battery")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if err := m.Verify(login.Token); err != nil {
		t.Fatalf("verify login session: %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	s := openAuthStore(t)
	m, now := newTestManager(s)
	if _, err := m.Setup("correct horse battery"); err != nil {
		t.Fatalf("setup: %v", err)
	}

	for i := 0; i < 5; i++ {
		if _, err := m.Login("10.0.0.5", "wrong password"); !errors.Is(err, ErrInvalidPassword) {
			t.Fatalf("attempt %d error = %v", i, err)
		}
	}

	_, err := m.Login("10.0.0.5", "correct horse battery")
	var limited *RateLimitError
	if !errors.As(err, &limited) {
		t.Fatalf("error = %v, want rate limit", err)
	}
	if limited.RetryAfter <= 0 || limited.RetryAfter > time.Minute {
		t.Fatalf("retry after = %s", limited.RetryAfter)
	}

	if _, err := m.Login("10.0.0.6", "correct horse battery"); err != nil {
		t.Fatalf("another address should not be limited: %v", err)
	}

	*now = now.Add(61 * time.Second)
	if _, err := m.Login("10.0.0.5", "correct horse battery"); err != nil {
		t.Fatalf("login after window: %v", err)
	}
}

func TestChangePasswordInvalidatesSessions(t *testing.T) {
	s := openAuthStore(t)
	m, _ := newTestManager(s)
	old, err := m.Setup("correct horse battery")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	if _, err := m.ChangePassword("wrong", "a new long password"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("wrong current error = %v", err)
	}
	fresh, err := m.ChangePassword("correct horse battery", "a new long password")
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if err := m.Verify(old.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("old session error = %v", err)
	}
	if err := m.Verify(fresh.Token); err != nil {
		t.Fatalf("new session: %v", err)
	}
	if _, err := m.Login("127.0.0.1", "correct horse battery"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("old password login error = %v", err)
	}
	if _, err := m.Login("127.0.0.1", "a new long password"); err != nil {
		t.Fatalf("new password login: %v", err)
	}
}

func TestLogoutInvalidatesSessions(t *testing.T) {
	s := openAuthStore(t)
	m, _ := newTestManager(s)
	session, err := m.Setup("correct horse battery")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := m.Logout(); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if err := m.Verify(session.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("session after logout = %v", err)
	}
}

func TestSessionExpiryAndTampering(t *testing.T) {
	s := openAuthStore(t)
	m, now := newTestManager(s)
	session, err := m.Setup("correct horse battery")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	tampered := session.Token[:len(session.Token)-1] + "x"
	if err := m.Verify(tampered); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("tampered token error = %v", err)
	}
	if err := m.Verify("not-a-token"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("garbage token error = %v", err)
	}

	*now = now.Add(DefaultSessionTTL + time.Second)
	if err := m.Verify(session.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestSessionSurvivesStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dockup.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	m, _ := newTestManager(s)
	session, err := m.Setup("correct horse battery")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s2, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	m2, _ := newTestManager(s2)
	if err := m2.Verify(session.Token); err != nil {
		t.Fatalf("verify after restart: %v", err)
	}
}

func TestValidatePasswordLength(t *testing.T) {
	if err := ValidatePassword(strings.Repeat("a", 10)); err != nil {
		t.Fatalf("10 chars: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("a", 9)); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("9 chars: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("a", 73)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("73 bytes: %v", err)
	}
}
