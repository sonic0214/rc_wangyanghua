package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"notify-service/internal/adapter"
	"notify-service/internal/api"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/model"
	"notify-service/internal/repository"
	"notify-service/internal/service"
	"notify-service/internal/worker"
	"notify-service/tests/testutil"
)

type simpleAdapter struct {
	name       string
	baseURL    string
	classifier *adapter.DefaultErrorClassifier
}

func (s *simpleAdapter) Name() string { return s.name }

func (s *simpleAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/callback", bytes.NewReader(body))
}

func (s *simpleAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	return s.classifier.ClassifyError(statusCode, responseBody, err)
}

func buildApp(t *testing.T, rateLimiter *middleware.RateLimiter, circuitBreaker *middleware.CircuitBreaker, mock *testutil.MockProvider) (*gin.Engine, *worker.RetryWorker) {
	gin.SetMode(gin.TestMode)
	db := testutil.NewTestDB(t)
	repo := repository.NewMessageRepo(db)

	registry := adapter.NewRegistry()
	registry.Register(&simpleAdapter{name: "provider-a", baseURL: mock.URL(), classifier: &adapter.DefaultErrorClassifier{}})

	httpClient := &http.Client{Timeout: time.Second}
	cfg := &config.RetryConfig{MaxImmediateRetries: 0, MaxCompensationTime: time.Minute, BackoffBase: 10 * time.Millisecond}
	svc := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, cfg)
	h := api.NewHandler(svc)

	r := gin.New()
	r.POST("/notify", h.SendNotify)
	r.GET("/notify/:message_id", h.GetStatus)

	w := worker.NewRetryWorker(repo, registry, circuitBreaker, httpClient, cfg)
	return r, w
}

func post(t *testing.T, r *gin.Engine, payload map[string]interface{}) (int, map[string]interface{}) {
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func TestProtectionScenarios(t *testing.T) {
	// rate limit scenario
	mock := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})
	defer mock.Close()
	limiter := middleware.NewRateLimiter(0, map[string]float64{})
	cb := middleware.NewCircuitBreaker(0.5, 10, 50*time.Millisecond)
	app, _ := buildApp(t, limiter, cb, mock)

	code, resp := post(t, app, map[string]interface{}{"provider": "provider-a", "biz_id": "biz_rl", "data": map[string]interface{}{"k": "v"}})
	if code != http.StatusAccepted || resp["status"] != "retrying" {
		t.Fatalf("expected retrying due to rate limit, code=%d resp=%v", code, resp)
	}

	// circuit breaker scenario
	mock2 := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusInternalServerError})
	defer mock2.Close()
	limiter2 := middleware.NewRateLimiter(1000, map[string]float64{})
	cb2 := middleware.NewCircuitBreaker(0.5, 1, 50*time.Millisecond)
	app2, _ := buildApp(t, limiter2, cb2, mock2)

	_, resp = post(t, app2, map[string]interface{}{"provider": "provider-a", "biz_id": "biz_fail", "data": map[string]interface{}{"k": "v"}})
	if resp["status"] != "retrying" {
		t.Fatalf("expected retrying on failure, resp=%v", resp)
	}

	// circuit should be open now; even if provider is healthy, request should be queued
	mock2.SetResponses([]testutil.MockResponse{{Status: http.StatusOK}})
	code, resp = post(t, app2, map[string]interface{}{"provider": "provider-a", "biz_id": "biz_open", "data": map[string]interface{}{"k": "v"}})
	if code != http.StatusAccepted || resp["status"] != "retrying" {
		t.Fatalf("expected retrying due to circuit open, code=%d resp=%v", code, resp)
	}
}
