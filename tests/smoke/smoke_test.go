package smoke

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

type smokeAdapter struct {
	name       string
	baseURL    string
	classifier *adapter.DefaultErrorClassifier
}

func (s *smokeAdapter) Name() string { return s.name }

func (s *smokeAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/callback", bytes.NewReader(body))
}

func (s *smokeAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	return s.classifier.ClassifyError(statusCode, responseBody, err)
}

func setupSmoke(t *testing.T, providers map[string]*testutil.MockProvider) (*gin.Engine, *repository.MessageRepo, *worker.RetryWorker) {
	gin.SetMode(gin.TestMode)
	db := testutil.NewTestDB(t)
	repo := repository.NewMessageRepo(db)

	registry := adapter.NewRegistry()
	for name, mock := range providers {
		registry.Register(&smokeAdapter{name: name, baseURL: mock.URL(), classifier: &adapter.DefaultErrorClassifier{}})
	}

	rateLimiter := middleware.NewRateLimiter(1000, map[string]float64{})
	circuitBreaker := middleware.NewCircuitBreaker(0.9, 100, 50*time.Millisecond)
	httpClient := &http.Client{Timeout: time.Second}
	cfg := &config.RetryConfig{MaxImmediateRetries: 0, MaxCompensationTime: time.Minute, BackoffBase: 10 * time.Millisecond}
	svc := service.NewNotifyService(registry, repo, rateLimiter, circuitBreaker, httpClient, cfg)
	h := api.NewHandler(svc)

	r := gin.New()
	r.POST("/notify", h.SendNotify)
	r.GET("/notify/:message_id", h.GetStatus)

	w := worker.NewRetryWorker(repo, registry, circuitBreaker, httpClient, cfg)
	return r, repo, w
}

func doPost(r *gin.Engine, payload map[string]interface{}) (int, map[string]interface{}) {
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func doGet(r *gin.Engine, messageID string) (int, map[string]interface{}) {
	req := httptest.NewRequest(http.MethodGet, "/notify/"+messageID, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func waitForStatus(t *testing.T, repo *repository.MessageRepo, messageID string, status model.MessageStatus) {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		msg, err := repo.FindByMessageID(messageID)
		if err == nil && msg != nil && msg.Status == status {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	msg, _ := repo.FindByMessageID(messageID)
	if msg == nil || msg.Status != status {
		t.Fatalf("status not reached: expected %s, got %v", status, msg)
	}
}

func TestSmokeFlow(t *testing.T) {
	t.Setenv("TEST_DB", "postgres")
	provider := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})
	defer provider.Close()

	r, repo, w := setupSmoke(t, map[string]*testutil.MockProvider{"provider-a": provider})

	// success
	code, resp := doPost(r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_ok",
		"data":     map[string]interface{}{"k": "v"},
	})
	if code != http.StatusOK || resp["status"] != "success" {
		t.Fatalf("expected success, code=%d resp=%v", code, resp)
	}

	// retrying then worker success
	provider.SetResponses([]testutil.MockResponse{{Status: http.StatusInternalServerError}, {Status: http.StatusOK}})
	code, resp = doPost(r, map[string]interface{}{
		"provider": "provider-a",
		"biz_id":   "biz_retry",
		"data":     map[string]interface{}{"k": "v"},
	})
	if code != http.StatusAccepted || resp["status"] != "retrying" {
		t.Fatalf("expected retrying, code=%d resp=%v", code, resp)
	}
	id := resp["message_id"].(string)
	// allow retry time
	time.Sleep(20 * time.Millisecond)
	_ = w.ProcessBatchOnce(context.Background())
	waitForStatus(t, repo, id, model.StatusSuccess)

	// GET status
	code, _ = doGet(r, id)
	if code != http.StatusOK {
		t.Fatalf("expected get status ok, got %d", code)
	}
}

func TestSmokeTwoProviders(t *testing.T) {
	t.Setenv("TEST_DB", "postgres")
	p1 := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})
	p2 := testutil.NewMockProvider(testutil.MockResponse{Status: http.StatusOK})
	defer p1.Close()
	defer p2.Close()

	r, repo, w := setupSmoke(t, map[string]*testutil.MockProvider{
		"provider-a": p1,
		"provider-b": p2,
	})

	// provider-a: success + retry
	p1.SetResponses([]testutil.MockResponse{{Status: http.StatusOK}, {Status: http.StatusInternalServerError}, {Status: http.StatusOK}})
	// provider-b: success + retry
	p2.SetResponses([]testutil.MockResponse{{Status: http.StatusOK}, {Status: http.StatusInternalServerError}, {Status: http.StatusOK}})

	ids := []string{}
	payloads := []map[string]interface{}{
		{"provider": "provider-a", "biz_id": "a_success", "data": map[string]interface{}{"k": "v"}},
		{"provider": "provider-a", "biz_id": "a_retry", "data": map[string]interface{}{"k": "v"}},
		{"provider": "provider-b", "biz_id": "b_success", "data": map[string]interface{}{"k": "v"}},
		{"provider": "provider-b", "biz_id": "b_retry", "data": map[string]interface{}{"k": "v"}},
	}

	for _, p := range payloads {
		_, resp := doPost(r, p)
		ids = append(ids, resp["message_id"].(string))
	}

	// process retries
	for i := 0; i < 5; i++ {
		time.Sleep(20 * time.Millisecond)
		_ = w.ProcessBatchOnce(context.Background())
	}

	for _, id := range ids {
		waitForStatus(t, repo, id, model.StatusSuccess)
	}
}
