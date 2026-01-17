package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestLoadConfigSuccess(t *testing.T) {
	yaml := `server:
  port: 9090
  read_timeout: 15s
  write_timeout: 20s

database:
  host: localhost
  port: 5432
  user: postgres
  password: postgres
  dbname: notify_service
  max_open_conns: 30
  max_idle_conns: 10

http_client:
  timeout: 4s
  dial_timeout: 6s
  max_idle_conns: 40
  max_idle_conns_per_host: 6
  max_conns_per_host: 6
  idle_conn_timeout: 120s

retry:
  max_immediate_retries: 2
  max_compensation_time: 5m
  backoff_base: 2s

worker:
  batch_size: 50
  concurrency: 5

rate_limit:
  default_qps: 120
  providers:
    ad-system-a: 50

circuit_breaker:
  failure_threshold: 0.6
  min_requests: 12
  open_duration: 45s
`
	path := writeTempFile(t, yaml)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.Server.Port != 9090 {
		t.Fatalf("expected port 9090, got %d", cfg.Server.Port)
	}
	if cfg.Server.ReadTimeout != 15*time.Second {
		t.Fatalf("expected read_timeout 15s, got %v", cfg.Server.ReadTimeout)
	}
	if cfg.HTTPClient.MaxConnsPerHost != 6 {
		t.Fatalf("expected max_conns_per_host 6, got %d", cfg.HTTPClient.MaxConnsPerHost)
	}
	if cfg.Retry.MaxCompensationTime != 5*time.Minute {
		t.Fatalf("expected max_compensation_time 5m, got %v", cfg.Retry.MaxCompensationTime)
	}
	if cfg.RateLimit.Providers["ad-system-a"] != 50 {
		t.Fatalf("expected provider qps 50, got %v", cfg.RateLimit.Providers["ad-system-a"])
	}
}

func TestLoadConfigFileNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil {
		t.Fatal("expected error for missing config file")
	}
}

func TestLoadConfigMissingRequiredField(t *testing.T) {
	yaml := `server:
  port: 8080

database:
  port: 5432
  user: postgres
  password: postgres
  dbname: notify_service
`
	path := writeTempFile(t, yaml)

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for missing database.host")
	}
	if !strings.Contains(err.Error(), "database.host") {
		t.Fatalf("expected error mentioning database.host, got %v", err)
	}
}

func TestLoadConfigTypeMismatch(t *testing.T) {
	yaml := `server:
  port: "not-a-number"

database:
  host: localhost
  port: 5432
  user: postgres
  password: postgres
  dbname: notify_service
`
	path := writeTempFile(t, yaml)

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for type mismatch")
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	yaml := `database:
  host: localhost
  user: postgres
  password: postgres
  dbname: notify_service
`
	path := writeTempFile(t, yaml)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Fatalf("expected default port 8080, got %d", cfg.Server.Port)
	}
	if cfg.HTTPClient.Timeout == 0 {
		t.Fatal("expected default http client timeout")
	}
	if cfg.Worker.BatchSize != 100 {
		t.Fatalf("expected default worker batch size 100, got %d", cfg.Worker.BatchSize)
	}
}
