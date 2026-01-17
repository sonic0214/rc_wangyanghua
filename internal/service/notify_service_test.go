package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"notify-service/internal/adapter"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/model"
	"notify-service/internal/repository"
)

func setupService(t *testing.T, registry *adapter.Registry, retryCfg *config.RetryConfig) (*NotifyService, *repository.MessageRepo) {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := repository.NewMessageRepo(db)
	rateLimiter := middleware.NewRateLimiter(100, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.5, 10, 30*time.Second)
	client := &http.Client{}
	service := NewNotifyService(registry, repo, rateLimiter, circuitBreaker, client, retryCfg)
	return service, repo
}

func TestNotifyServiceIdempotentDuplicate(t *testing.T) {
	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter("https://example.com", "test-key"))
	svc, repo := setupService(t, registry, &config.RetryConfig{MaxImmediateRetries: 0, BackoffBase: time.Second})

	payload, _ := json.Marshal(map[string]interface{}{"k": "v"})
	msg := &model.Message{
		MessageID: "msg_1",
		BizID:     "biz_1",
		Provider:  "ad-system-a",
		Payload:   datatypes.JSON(payload),
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := repo.Create(msg); err != nil {
		t.Fatalf("create error: %v", err)
	}

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_1",
		Data:     map[string]interface{}{"k": "v"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "duplicate" {
		t.Fatalf("expected duplicate, got %s", resp.Status)
	}
	if resp.MessageID != "msg_1" {
		t.Fatalf("expected message_id msg_1, got %s", resp.MessageID)
	}
}

func TestNotifyServiceSuccessSend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	svc, _ := setupService(t, registry, &config.RetryConfig{MaxImmediateRetries: 0, BackoffBase: time.Second})

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_2",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "success" {
		t.Fatalf("expected success, got %s", resp.Status)
	}
}

func TestNotifyServiceRetryExhausted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	svc, _ := setupService(t, registry, &config.RetryConfig{MaxImmediateRetries: 3, BackoffBase: time.Second})

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_retry",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "retrying" {
		t.Fatalf("expected retrying, got %s", resp.Status)
	}
}

func TestNotifyServiceRetrySuccess(t *testing.T) {
	var count int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if count <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	svc, _ := setupService(t, registry, &config.RetryConfig{MaxImmediateRetries: 3, BackoffBase: time.Second})

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_retry_success",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "success" {
		t.Fatalf("expected success, got %s", resp.Status)
	}
}

func TestNotifyServiceFatalClientErrorDead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	svc, repo := setupService(t, registry, &config.RetryConfig{MaxImmediateRetries: 2, BackoffBase: time.Second})

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_4xx",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "dead" {
		t.Fatalf("expected dead, got %s", resp.Status)
	}

	found, err := repo.FindByBizIDAndProvider("biz_4xx", "ad-system-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found == nil || found.LastError == "" {
		t.Fatal("expected last_error persisted")
	}
}

func TestNotifyServiceRateLimited(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := repository.NewMessageRepo(db)

	// QPS=0 -> always rate limited
	rateLimiter := middleware.NewRateLimiter(0, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.5, 10, 30*time.Second)
	retryCfg := &config.RetryConfig{MaxImmediateRetries: 0, BackoffBase: time.Second}
	svc := NewNotifyService(registry, repo, rateLimiter, circuitBreaker, &http.Client{}, retryCfg)

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_rl",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "retrying" {
		t.Fatalf("expected retrying, got %s", resp.Status)
	}
}

func TestNotifyServiceCircuitOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "test-key"))

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := repository.NewMessageRepo(db)

	rateLimiter := middleware.NewRateLimiter(100, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.5, 1, 30*time.Second)
	// force open by recording failure beyond min requests
	circuitBreaker.RecordFailure("ad-system-a")

	retryCfg := &config.RetryConfig{MaxImmediateRetries: 0, BackoffBase: time.Second}
	svc := NewNotifyService(registry, repo, rateLimiter, circuitBreaker, &http.Client{}, retryCfg)

	resp, err := svc.SendNotify(context.Background(), &NotifyRequest{
		Provider: "ad-system-a",
		BizID:    "biz_cb",
		Data:     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if err != nil {
		t.Fatalf("SendNotify error: %v", err)
	}
	if resp.Status != "retrying" {
		t.Fatalf("expected retrying, got %s", resp.Status)
	}
}
