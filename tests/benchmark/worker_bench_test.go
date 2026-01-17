package benchmark

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"gorm.io/datatypes"

	"notify-service/internal/adapter"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/repository"
	"notify-service/internal/worker"
	"notify-service/tests/testutil"
)

func BenchmarkWorkerProcessBatch(b *testing.B) {
	db := testutil.NewTestDB(b)
	repo := repository.NewMessageRepo(db)

	mock := testutil.NewMockProvider(testutil.MockResponse{Status: 200})
	defer mock.Close()

	registry := adapter.NewRegistry()
	registry.Register(adapter.NewAdSystemAAdapter(mock.URL(), "key"))

	cb := middleware.NewCircuitBreaker(0.9, 1000, time.Second)
	cfg := &config.RetryConfig{MaxCompensationTime: time.Minute, BackoffBase: time.Millisecond}
	w := worker.NewRetryWorker(repo, registry, cb, &http.Client{Timeout: time.Second}, cfg)

	payload, _ := json.Marshal(map[string]interface{}{"k": "v"})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := 0; j < 50; j++ {
			msg := testutil.NewMessage(
				testutil.WithProvider("ad-system-a"),
				testutil.WithPayload(datatypes.JSON(payload)),
				testutil.WithRetrying(time.Now().Add(-time.Millisecond), 0),
			)
			_ = repo.Create(msg)
		}
		_ = w.ProcessBatchOnce(context.Background())
	}
}
