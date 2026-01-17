package benchmark

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"notify-service/tests/testutil"
)

type benchAdapter struct {
	name       string
	baseURL    string
	classifier *adapter.DefaultErrorClassifier
}

func (b *benchAdapter) Name() string { return b.name }

func (b *benchAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodPost, b.baseURL+"/callback", bytes.NewReader(body))
}

func (b *benchAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	return b.classifier.ClassifyError(statusCode, responseBody, err)
}

func BenchmarkNotifyAPI(b *testing.B) {
	gin.SetMode(gin.TestMode)
	db := testutil.NewTestDB(b)
	repo := repository.NewMessageRepo(db)

	mock := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})
	defer mock.Close()

	registry := adapter.NewRegistry()
	registry.Register(&benchAdapter{name: "provider-a", baseURL: mock.URL(), classifier: &adapter.DefaultErrorClassifier{}})

	rateLimiter := middleware.NewRateLimiter(100000, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.9, 10000, time.Second)
	httpClient := &http.Client{Timeout: time.Second}
	cfg := &config.RetryConfig{MaxImmediateRetries: 0, MaxCompensationTime: time.Minute, BackoffBase: time.Millisecond}
	svc := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, cfg)
	h := api.NewHandler(svc)

	r := gin.New()
	r.POST("/notify", h.SendNotify)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		payload := map[string]interface{}{
			"provider": "provider-a",
			"biz_id":   fmt.Sprintf("bench_%d", i),
			"data":     map[string]interface{}{"k": "v"},
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}
