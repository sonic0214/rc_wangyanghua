package httpclient

import (
	"net/http"
	"testing"
	"time"

	"notify-service/internal/config"
)

func TestNewHTTPClientConfigApplied(t *testing.T) {
	cfg := config.HTTPClientConfig{
		Timeout:             4 * time.Second,
		DialTimeout:         6 * time.Second,
		MaxIdleConns:        40,
		MaxIdleConnsPerHost: 7,
		MaxConnsPerHost:     9,
		IdleConnTimeout:     120 * time.Second,
	}

	client := NewHTTPClient(cfg)
	if client.Timeout != cfg.Timeout {
		t.Fatalf("expected timeout %v, got %v", cfg.Timeout, client.Timeout)
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", client.Transport)
	}

	if transport.MaxIdleConns != cfg.MaxIdleConns {
		t.Fatalf("expected MaxIdleConns %d, got %d", cfg.MaxIdleConns, transport.MaxIdleConns)
	}
	if transport.MaxIdleConnsPerHost != cfg.MaxIdleConnsPerHost {
		t.Fatalf("expected MaxIdleConnsPerHost %d, got %d", cfg.MaxIdleConnsPerHost, transport.MaxIdleConnsPerHost)
	}
	if transport.MaxConnsPerHost != cfg.MaxConnsPerHost {
		t.Fatalf("expected MaxConnsPerHost %d, got %d", cfg.MaxConnsPerHost, transport.MaxConnsPerHost)
	}
	if transport.IdleConnTimeout != cfg.IdleConnTimeout {
		t.Fatalf("expected IdleConnTimeout %v, got %v", cfg.IdleConnTimeout, transport.IdleConnTimeout)
	}
}
