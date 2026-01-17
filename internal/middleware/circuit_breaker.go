package middleware

import (
	"sync"
	"time"
)

// State represents circuit breaker state.
type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

// CircuitBreaker maintains breaker state per provider.
type CircuitBreaker struct {
	mu               sync.RWMutex
	breakers         map[string]*breaker
	failureThreshold float64
	minRequests      int
	openDuration     time.Duration
}

type breaker struct {
	state       State
	failures    int
	successes   int
	total       int
	lastFailure time.Time
}

func NewCircuitBreaker(failureThreshold float64, minRequests int, openDuration time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		breakers:         make(map[string]*breaker),
		failureThreshold: failureThreshold,
		minRequests:      minRequests,
		openDuration:     openDuration,
	}
}

func (cb *CircuitBreaker) Allow(provider string) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	b := cb.getBreaker(provider)
	switch b.state {
	case StateClosed:
		return true
	case StateOpen:
		if time.Since(b.lastFailure) > cb.openDuration {
			b.state = StateHalfOpen
			return true
		}
		return false
	case StateHalfOpen:
		return true
	default:
		return true
	}
}

func (cb *CircuitBreaker) RecordSuccess(provider string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	b := cb.getBreaker(provider)
	b.successes++
	b.total++

	if b.state == StateHalfOpen {
		b.state = StateClosed
		b.failures = 0
		b.successes = 0
		b.total = 0
	}
}

func (cb *CircuitBreaker) RecordFailure(provider string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	b := cb.getBreaker(provider)
	b.failures++
	b.total++
	b.lastFailure = time.Now()

	if b.state == StateHalfOpen {
		b.state = StateOpen
		return
	}

	if b.total >= cb.minRequests {
		failureRate := float64(b.failures) / float64(b.total)
		if failureRate >= cb.failureThreshold {
			b.state = StateOpen
		}
	}
}

func (cb *CircuitBreaker) getBreaker(provider string) *breaker {
	if b, exists := cb.breakers[provider]; exists {
		return b
	}
	b := &breaker{state: StateClosed}
	cb.breakers[provider] = b
	return b
}
