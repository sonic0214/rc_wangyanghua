package middleware

import (
	"sync"

	"golang.org/x/time/rate"
)

// RateLimiter applies per-provider token bucket limits.
type RateLimiter struct {
	mu         sync.RWMutex
	limiters   map[string]*rate.Limiter
	defaultQPS float64
	config     map[string]float64
}

func NewRateLimiter(defaultQPS float64, config map[string]float64) *RateLimiter {
	return &RateLimiter{
		limiters:   make(map[string]*rate.Limiter),
		defaultQPS: defaultQPS,
		config:     config,
	}
}

func (r *RateLimiter) Allow(provider string) bool {
	limiter := r.getLimiter(provider)
	return limiter.Allow()
}

func (r *RateLimiter) getLimiter(provider string) *rate.Limiter {
	r.mu.RLock()
	limiter, exists := r.limiters[provider]
	r.mu.RUnlock()
	if exists {
		return limiter
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if limiter, exists = r.limiters[provider]; exists {
		return limiter
	}

	qps := r.defaultQPS
	if configQPS, ok := r.config[provider]; ok {
		qps = configQPS
	}

	limiter = rate.NewLimiter(rate.Limit(qps), int(qps))
	r.limiters[provider] = limiter
	return limiter
}
