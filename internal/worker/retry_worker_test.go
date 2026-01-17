package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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

func setupWorker(t *testing.T) (*RetryWorker, *repository.MessageRepo, *adapter.Registry) {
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
	registry := adapter.NewRegistry()
	cb := middleware.NewCircuitBreaker(0.5, 10, 30*time.Second)
	cfg := &config.RetryConfig{MaxCompensationTime: 10 * time.Minute, BackoffBase: time.Second}
	worker := NewRetryWorker(repo, registry, cb, &http.Client{}, cfg)
	return worker, repo, registry
}

func createRetryingMessage(t *testing.T, repo *repository.MessageRepo, provider, bizID string, nextRetryAt time.Time, createdAt time.Time) *model.Message {
	t.Helper()
	payload, _ := json.Marshal(map[string]interface{}{"user_id": "u1", "event": "register"})
	msg := &model.Message{
		MessageID:   bizID + "_msg",
		BizID:       bizID,
		Provider:    provider,
		Payload:     datatypes.JSON(payload),
		Status:      model.StatusRetrying,
		RetryCount:  0,
		NextRetryAt: &nextRetryAt,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}
	if err := repo.Create(msg); err != nil {
		t.Fatalf("create message: %v", err)
	}
	return msg
}

func TestFindRetryable(t *testing.T) {
	worker, repo, _ := setupWorker(t)
	now := time.Now()

	createRetryingMessage(t, repo, "p1", "biz_ready", now.Add(-1*time.Second), now)
	createRetryingMessage(t, repo, "p1", "biz_future", now.Add(1*time.Hour), now)
	payload, _ := json.Marshal(map[string]interface{}{"k": "v"})
	_ = repo.Create(&model.Message{MessageID: "pending", BizID: "b2", Provider: "p1", Payload: datatypes.JSON(payload), Status: model.StatusPending, CreatedAt: now, UpdatedAt: now})

	msgs, err := worker.repo.FindRetryable(now, 10)
	if err != nil {
		t.Fatalf("FindRetryable error: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 retryable message, got %d", len(msgs))
	}
	if msgs[0].BizID != "biz_ready" {
		t.Fatalf("expected biz_ready, got %s", msgs[0].BizID)
	}
}

func TestWorkerMarksDeadAfterMaxCompensation(t *testing.T) {
	worker, repo, registry := setupWorker(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "key"))

	createdAt := time.Now().Add(-11 * time.Minute)
	msg := createRetryingMessage(t, repo, "ad-system-a", "biz_dead", time.Now().Add(-time.Second), createdAt)

	worker.processOne(context.Background(), msg)

	found, err := repo.FindByBizIDAndProvider("biz_dead", "ad-system-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found.Status != model.StatusDead {
		t.Fatalf("expected dead, got %s", found.Status)
	}
}

func TestWorkerSuccessMarksSuccess(t *testing.T) {
	worker, repo, registry := setupWorker(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "key"))
	msg := createRetryingMessage(t, repo, "ad-system-a", "biz_success", time.Now().Add(-time.Second), time.Now())

	worker.processOne(context.Background(), msg)

	found, err := repo.FindByBizIDAndProvider("biz_success", "ad-system-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found.Status != model.StatusSuccess {
		t.Fatalf("expected success, got %s", found.Status)
	}
}

func TestWorkerRetryUpdatesRetryCount(t *testing.T) {
	worker, repo, registry := setupWorker(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "key"))
	start := time.Now()
	msg := createRetryingMessage(t, repo, "ad-system-a", "biz_retry", time.Now().Add(-time.Second), time.Now())

	worker.processOne(context.Background(), msg)

	found, err := repo.FindByBizIDAndProvider("biz_retry", "ad-system-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found.RetryCount != 1 {
		t.Fatalf("expected retry_count 1, got %d", found.RetryCount)
	}
	if found.NextRetryAt == nil {
		t.Fatal("expected next_retry_at set")
	}
	if found.NextRetryAt.Sub(start) < 1500*time.Millisecond {
		t.Fatalf("expected backoff around 2s, got %v", found.NextRetryAt.Sub(start))
	}
	if found.Status != model.StatusRetrying {
		t.Fatalf("expected retrying, got %s", found.Status)
	}
}

func TestWorkerFatalErrorMarksDead(t *testing.T) {
	worker, repo, registry := setupWorker(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "key"))
	msg := createRetryingMessage(t, repo, "ad-system-a", "biz_fatal", time.Now().Add(-time.Second), time.Now())

	worker.processOne(context.Background(), msg)

	found, err := repo.FindByBizIDAndProvider("biz_fatal", "ad-system-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found.Status != model.StatusDead {
		t.Fatalf("expected dead, got %s", found.Status)
	}
	if found.LastError == "" {
		t.Fatal("expected last_error set")
	}
}

func TestWorkerConcurrencyLimit(t *testing.T) {
	worker, repo, registry := setupWorker(t)
	worker.batchSize = 10
	worker.concurrency = 1

	var active int32
	var maxActive int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&active, 1)
		for {
			prev := atomic.LoadInt32(&maxActive)
			if cur <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, cur) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	registry.Register(adapter.NewAdSystemAAdapter(server.URL, "key"))

	now := time.Now()
	createRetryingMessage(t, repo, "ad-system-a", "biz_c1", now.Add(-time.Second), now)
	createRetryingMessage(t, repo, "ad-system-a", "biz_c2", now.Add(-time.Second), now)
	createRetryingMessage(t, repo, "ad-system-a", "biz_c3", now.Add(-time.Second), now)

	worker.processBatch(context.Background())

	if maxActive > 1 {
		t.Fatalf("expected max concurrency 1, got %d", maxActive)
	}
}

func TestWorkerRunStopsOnContextCancel(t *testing.T) {
	worker, _, _ := setupWorker(t)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop on context cancel")
	}
}
