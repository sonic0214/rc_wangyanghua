package adapter

import (
	"context"
	"net/http"
	"sync"

	"notify-service/internal/model"
)

// Adapter defines the minimum interface for registering adapters.
// Concrete methods will be implemented in later user stories.
type Adapter interface {
	Name() string
	Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error)
	ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail
}

// Registry stores adapters by provider name.
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
}

func NewRegistry() *Registry {
	return &Registry{adapters: make(map[string]Adapter)}
}

func (r *Registry) Register(adapter Adapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if adapter == nil {
		return
	}
	r.adapters[adapter.Name()] = adapter
}

func (r *Registry) Get(provider string) Adapter {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.adapters[provider]
}

func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.adapters))
	for name := range r.adapters {
		names = append(names, name)
	}
	return names
}
