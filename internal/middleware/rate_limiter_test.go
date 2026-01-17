package middleware

import (
	"testing"
	"time"
)

func TestRateLimiterAllowExceedQPS(t *testing.T) {
	limiter := NewRateLimiter(1, map[string]float64{})

	if !limiter.Allow("p1") {
		t.Fatal("expected first request allowed")
	}
	if limiter.Allow("p1") {
		t.Fatal("expected second request blocked")
	}
}

func TestRateLimiterDifferentProviders(t *testing.T) {
	limiter := NewRateLimiter(1, map[string]float64{})

	if !limiter.Allow("p1") {
		t.Fatal("expected p1 allowed")
	}
	if !limiter.Allow("p2") {
		t.Fatal("expected p2 allowed independently")
	}
}

func TestRateLimiterRecovery(t *testing.T) {
	limiter := NewRateLimiter(1, map[string]float64{})

	if !limiter.Allow("p1") {
		t.Fatal("expected first request allowed")
	}
	if limiter.Allow("p1") {
		t.Fatal("expected second request blocked")
	}

	time.Sleep(1100 * time.Millisecond)
	if !limiter.Allow("p1") {
		t.Fatal("expected token to refill")
	}
}
