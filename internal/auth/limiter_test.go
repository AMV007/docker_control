package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	l := NewLimiter(3, time.Minute, WithLimiterClock(clock))

	if !l.Allow("a") {
		t.Fatal("first attempt should be allowed")
	}
	for i := 0; i < 3; i++ {
		l.Fail("a")
	}
	if l.Allow("a") {
		t.Fatal("attempt should be blocked")
	}
	if retry := l.RetryAfter("a"); retry != time.Minute {
		t.Fatalf("retry after = %s", retry)
	}
	if !l.Allow("b") {
		t.Fatal("another key should be allowed")
	}

	now = now.Add(30 * time.Second)
	if l.Allow("a") {
		t.Fatal("attempt should still be blocked")
	}
	if retry := l.RetryAfter("a"); retry != 30*time.Second {
		t.Fatalf("retry after = %s", retry)
	}

	now = now.Add(31 * time.Second)
	if !l.Allow("a") {
		t.Fatal("attempt should be allowed after the window")
	}
	l.Reset("a")
	if l.RetryAfter("a") != 0 {
		t.Fatal("reset should clear retry")
	}
}
