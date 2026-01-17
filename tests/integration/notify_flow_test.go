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

type testAdapter struct {
	name       string
	baseURL    string
	classifier *adapter.DefaultErrorClassifier
}

func (t *testAdapter) Name() string { return t.name }

func (t *testAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/callback", bytes.NewReader(body))
}

func (t *testAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	return t.classifier.ClassifyError(statusCode, responseBody, err)
}

func setupApp(t *testing.T) (*gin.Engine, *repository.MessageRepo, *worker.RetryWorker, *testutil.MockProvider) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db := testutil.NewTestDB(t)
	repo := repository.NewMessageRepo(db)

	mock := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})

	registry := adapter.NewRegistry()
	registry.Register(&testAdapter{
		name:       "provider-a",
		baseURL:    mock.URL(),
		classifier: &adapter.DefaultErrorClassifier{},
	})

	rateLimiter := middleware.NewRateLimiter(1000, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.9, 100, 50*time.Millisecond)
	httpClient := &http.Client{Timeout: time.Second}
	cfg := &config.RetryConfig{
		MaxImmediateRetries: 0,
		MaxCompensationTime: time.Minute,
		BackoffBase:         10 * time.Millisecond,
	}

	svc := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, cfg)
	h := api.NewHandler(svc)

	r := gin.New()
	r.POST("/notify", h.SendNotify)
	r.GET("/notify/:message_id", h.GetStatus)

	w := worker.NewRetryWorker(repo, registry, circuitBreaker, httpClient, cfg)

	return r, repo, w, mock
}

func postNotify(t *testing.T, r *gin.Engine, payload map[string]interface{}) (int, map[string]interface{}) {
	t.Helper()
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func getStatus(t *testing.T, r *gin.Engine, messageID string) (int, map[string]interface{}) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, "/notify/"+messageID, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func TestNotifyFlow(t *testing.T) {
	r, repo, w, mock := setupApp(t)
	defer mock.Close()

	// 200 success
	mock.SetResponses([]testutil.MockResponse{{Status: http.StatusOK}})
	code, resp := postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_ok",
		"data":     map[string]interface{}{"user_id": "u1", "event": "register"},
	})
	if code != http.StatusOK || resp["status"] != "success" {
		t.Fatalf("expected success, code=%d resp=%v", code, resp)
	}

	// 500 -> retrying -> worker success
	mock.SetResponses([]testutil.MockResponse{{Status: http.StatusInternalServerError}, {Status: http.StatusOK}})
	code, resp = postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_retry",
		"data":     map[string]interface{}{"user_id": "u2", "event": "register"},
	})
	if code != http.StatusAccepted || resp["status"] != "retrying" {
		t.Fatalf("expected retrying, code=%d resp=%v", code, resp)
	}
	messageID := resp["message_id"].(string)
	time.Sleep(20 * time.Millisecond)
	_ = w.ProcessBatchOnce(context.Background())

	msg, err := repo.FindByMessageID(messageID)
	if err != nil {
		t.Fatalf("find message: %v", err)
	}
	if msg.Status != model.StatusSuccess {
		t.Fatalf("expected success after worker, got %s", msg.Status)
	}

	// 400 -> dead
	mock.SetResponses([]testutil.MockResponse{{Status: http.StatusBadRequest}})
	code, resp = postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_dead",
		"data":     map[string]interface{}{"user_id": "u3", "event": "register"},
	})
	if code != http.StatusOK || resp["status"] != "dead" {
		t.Fatalf("expected dead, code=%d resp=%v", code, resp)
	}
	deadID := resp["message_id"].(string)
	code, _ = getStatus(t, r, deadID)
	if code != http.StatusOK {
		t.Fatalf("expected status ok, got %d", code)
	}

	// 429 -> retrying
	mock.SetResponses([]testutil.MockResponse{{Status: http.StatusTooManyRequests}})
	code, resp = postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_429",
		"data":     map[string]interface{}{"user_id": "u4", "event": "register"},
	})
	if code != http.StatusAccepted || resp["status"] != "retrying" {
		t.Fatalf("expected retrying, code=%d resp=%v", code, resp)
	}

	// idempotent duplicate
	mock.SetResponses([]testutil.MockResponse{{Status: http.StatusOK}})
	_, resp = postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_dup",
		"data":     map[string]interface{}{"user_id": "u5", "event": "register"},
	})
	_, resp = postNotify(t, r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_dup",
		"data":     map[string]interface{}{"user_id": "u5", "event": "register"},
	})
	if resp["status"] != "duplicate" {
		t.Fatalf("expected duplicate, got %v", resp)
	}
}
