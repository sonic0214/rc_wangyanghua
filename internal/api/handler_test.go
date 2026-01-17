package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"notify-service/internal/adapter"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/model"
	"notify-service/internal/repository"
	"notify-service/internal/service"
)

func setupHandler(t *testing.T, registry *adapter.Registry) (*gin.Engine, *repository.MessageRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)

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
	cfg := &config.RetryConfig{MaxImmediateRetries: 0, BackoffBase: time.Second}
	svc := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, &http.Client{}, cfg)
	apiHandler := NewHandler(svc)

	r := gin.New()
	r.POST("/notify", apiHandler.SendNotify)
	r.GET("/notify/:message_id", apiHandler.GetStatus)
	return r, repo
}

func TestSendNotifyValidation(t *testing.T) {
	registry := adapter.NewRegistry()
	r, _ := setupHandler(t, registry)

	cases := []map[string]interface{}{
		{"biz_id": "b1", "data": map[string]interface{}{}},
		{"provider": "p1", "data": map[string]interface{}{}},
		{"provider": "p1", "biz_id": "b1"},
	}

	for _, payload := range cases {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	}
}

func TestSendNotifyProviderNotFound(t *testing.T) {
	registry := adapter.NewRegistry()
	r, _ := setupHandler(t, registry)

	payload := map[string]interface{}{
		"provider": "missing-provider",
		"biz_id":   "b1",
		"data":     map[string]interface{}{"k": "v"},
	}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetStatusNotFound(t *testing.T) {
	registry := adapter.NewRegistry()
	r, _ := setupHandler(t, registry)

	req := httptest.NewRequest(http.MethodGet, "/notify/not_exist", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetStatusInvalidMessageID(t *testing.T) {
	registry := adapter.NewRegistry()
	r, _ := setupHandler(t, registry)

	invalidID := make([]byte, 65)
	for i := range invalidID {
		invalidID[i] = 'a'
	}

	req := httptest.NewRequest(http.MethodGet, "/notify/"+string(invalidID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetStatusSuccess(t *testing.T) {
	registry := adapter.NewRegistry()
	r, repo := setupHandler(t, registry)

	now := time.Now()
	msg := &model.Message{
		MessageID: "msg_123",
		BizID:     "biz_123",
		Provider:  "provider-a",
		Payload:   datatypes.JSON([]byte(`{"k":"v"}`)),
		Status:    model.StatusSuccess,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.Create(msg); err != nil {
		t.Fatalf("create msg: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/notify/msg_123", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}
