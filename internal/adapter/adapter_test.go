package adapter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestAdSystemAAdapterTransformSuccess(t *testing.T) {
	adapter := NewAdSystemAAdapter("https://example.com", "test-key")

	data := map[string]interface{}{
		"user_id": "user_001",
		"event":   "register",
	}

	req, err := adapter.Transform(context.Background(), data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if req.Method != http.MethodPost {
		t.Fatalf("expected POST, got %s", req.Method)
	}
	if req.URL.String() != "https://example.com/callback" {
		t.Fatalf("unexpected url: %s", req.URL.String())
	}
	if req.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("expected content-type application/json")
	}
	if req.Header.Get("X-API-Key") != "test-key" {
		t.Fatalf("expected X-API-Key header")
	}

	bodyBytes, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("read body error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		t.Fatalf("unmarshal body error: %v", err)
	}
	if payload["user_id"] != "user_001" || payload["event"] != "register" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestAdSystemAAdapterTransformFailure(t *testing.T) {
	adapter := NewAdSystemAAdapter("https://example.com", "test-key")
	data := map[string]interface{}{
		"user_id": make(chan int),
	}

	_, err := adapter.Transform(context.Background(), data)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
