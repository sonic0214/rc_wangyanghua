package adapter

import (
	"context"
	"net/http"
	"testing"

	"notify-service/internal/model"
)

type testAdapter struct{ name string }

func (t testAdapter) Name() string { return t.name }

func (t testAdapter) Transform(_ context.Context, _ map[string]interface{}) (*http.Request, error) {
	return &http.Request{}, nil
}

func (t testAdapter) ClassifyError(_ int, _ []byte, _ error) *model.ErrorDetail {
	return &model.ErrorDetail{Category: model.ErrorCategorySuccess}
}

func TestRegistryRegisterAndGet(t *testing.T) {
	registry := NewRegistry()
	adapter := testAdapter{name: "provider-a"}

	registry.Register(adapter)

	got := registry.Get("provider-a")
	if got == nil {
		t.Fatal("expected adapter, got nil")
	}
	if got.Name() != "provider-a" {
		t.Fatalf("expected provider-a, got %s", got.Name())
	}
}

func TestRegistryList(t *testing.T) {
	registry := NewRegistry()
	registry.Register(testAdapter{name: "provider-a"})
	registry.Register(testAdapter{name: "provider-b"})

	providers := registry.List()
	if len(providers) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(providers))
	}
}
