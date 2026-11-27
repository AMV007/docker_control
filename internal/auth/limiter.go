package auth

import (
	"sync"
	"time"
)

// Limiter tracks failed login attempts per key.
type Limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	limit    int
	window   time.Duration
	now      func() time.Time
}

// LimiterOption customizes a Limiter.
type LimiterOption func(*Limiter)

// NewLimiter creates a failure limiter.
func NewLimiter(limit int, window time.Duration, opts ...LimiterOption) *Limiter {
	if limit < 1 {
		limit = 5
	}
	if window <= 0 {
		window = time.Minute
	}
	l := &Limiter{
		failures: map[string][]time.Time{},
		limit:    limit,
		window:   window,
		now:      time.Now,
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// WithLimiterClock overrides the limiter clock for tests.
func WithLimiterClock(now func() time.Time) LimiterOption {
	return func(l *Limiter) {
		if now != nil {
			l.now = now
		}
	}
}

// Allow reports whether key may attempt a login.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	failures := l.prune(key)
	return len(failures) < l.limit
}

// Fail records a failed attempt.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	failures := l.prune(key)
	if len(failures) >= l.limit {
		return
	}
	l.failures[key] = append(failures, l.now())
}

// Reset clears the failures for key after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.failures, key)
	l.mu.Unlock()
}

// RetryAfter returns how long key must wait before another attempt.
func (l *Limiter) RetryAfter(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	failures := l.prune(key)
	if len(failures) < l.limit {
		return 0
	}
	remaining := failures[0].Add(l.window).Sub(l.now())
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (l *Limiter) prune(key string) []time.Time {
	cutoff := l.now().Add(-l.window)
	failures := l.failures[key]
	kept := failures[:0]
	for _, attempt := range failures {
		if attempt.After(cutoff) {
			kept = append(kept, attempt)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = kept
	return kept
}
