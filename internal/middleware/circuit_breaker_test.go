package middleware

import (
	"testing"
	"time"
)

func TestCircuitBreakerOpensOnFailureRate(t *testing.T) {
	cb := NewCircuitBreaker(0.5, 2, 50*time.Millisecond)

	cb.RecordFailure("p1")
	cb.RecordFailure("p1")

	if cb.Allow("p1") {
		t.Fatal("expected breaker open")
	}
}

func TestCircuitBreakerMinRequests(t *testing.T) {
	cb := NewCircuitBreaker(0.5, 5, 50*time.Millisecond)

	cb.RecordFailure("p1")
	cb.RecordFailure("p1")
	cb.RecordFailure("p1")
	cb.RecordFailure("p1")

	if !cb.Allow("p1") {
		t.Fatal("expected breaker still closed before min requests")
	}
}

func TestCircuitBreakerHalfOpenToClosedOnSuccess(t *testing.T) {
	cb := NewCircuitBreaker(0.5, 2, 20*time.Millisecond)

	cb.RecordFailure("p1")
	cb.RecordFailure("p1")
	if cb.Allow("p1") {
		t.Fatal("expected breaker open")
	}

	time.Sleep(25 * time.Millisecond)
	if !cb.Allow("p1") {
		t.Fatal("expected half-open allow")
	}

	cb.RecordSuccess("p1")
	if !cb.Allow("p1") {
		t.Fatal("expected breaker closed after success")
	}
}

func TestCircuitBreakerOpenTransitionsToHalfOpen(t *testing.T) {
	cb := NewCircuitBreaker(0.5, 2, 20*time.Millisecond)

	cb.RecordFailure("p1")
	cb.RecordFailure("p1")
	if cb.Allow("p1") {
		t.Fatal("expected breaker open")
	}

	time.Sleep(25 * time.Millisecond)
	if !cb.Allow("p1") {
		t.Fatal("expected half-open allow after open duration")
	}
}
