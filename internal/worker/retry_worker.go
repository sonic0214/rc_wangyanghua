package worker

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"notify-service/internal/adapter"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/model"
	"notify-service/internal/repository"
)

// RetryWorker placeholder for async retries.
type RetryWorker struct {
	repo           *repository.MessageRepo
	registry       *adapter.Registry
	circuitBreaker *middleware.CircuitBreaker
	httpClient     *http.Client
	config         *config.RetryConfig
	batchSize      int
	concurrency    int
}

func NewRetryWorker(
	repo *repository.MessageRepo,
	registry *adapter.Registry,
	circuitBreaker *middleware.CircuitBreaker,
	httpClient *http.Client,
	cfg *config.RetryConfig,
) *RetryWorker {
	return &RetryWorker{
		repo:           repo,
		registry:       registry,
		circuitBreaker: circuitBreaker,
		httpClient:     httpClient,
		config:         cfg,
		batchSize:      100,
		concurrency:    10,
	}
}

func (w *RetryWorker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			count := w.processBatch(ctx)
			if count == 0 {
				time.Sleep(1 * time.Second)
			}
		}
	}
}

// ProcessBatchOnce exposes one batch processing for tests/benchmarks.
func (w *RetryWorker) ProcessBatchOnce(ctx context.Context) int {
	return w.processBatch(ctx)
}

func (w *RetryWorker) processBatch(ctx context.Context) int {
	messages, err := w.repo.FindRetryable(time.Now(), w.batchSize)
	if err != nil {
		log.Printf("FindRetryable error: %v", err)
		return 0
	}
	if len(messages) == 0 {
		return 0
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, w.concurrency)

	for _, msg := range messages {
		wg.Add(1)
		sem <- struct{}{}

		go func(m *model.Message) {
			defer wg.Done()
			defer func() { <-sem }()

			w.processOne(ctx, m)
		}(msg)
	}

	wg.Wait()
	return len(messages)
}

func (w *RetryWorker) processOne(ctx context.Context, msg *model.Message) {
	if time.Since(msg.CreatedAt) > w.config.MaxCompensationTime {
		msg.Status = model.StatusDead
		msg.LastError = "exceeded max compensation time"
		msg.UpdatedAt = time.Now()
		_ = w.repo.Update(msg)
		return
	}

	if !w.circuitBreaker.Allow(msg.Provider) {
		return
	}

	adp := w.registry.Get(msg.Provider)
	if adp == nil {
		msg.Status = model.StatusDead
		msg.LastError = "provider not found"
		msg.UpdatedAt = time.Now()
		_ = w.repo.Update(msg)
		return
	}

	detail := w.doSend(ctx, adp, msg)
	if detail.IsSuccess() {
		msg.Status = model.StatusSuccess
		msg.UpdatedAt = time.Now()
		_ = w.repo.Update(msg)
		w.circuitBreaker.RecordSuccess(msg.Provider)
		return
	}

	w.circuitBreaker.RecordFailure(msg.Provider)

	if detail.IsFatal() {
		msg.Status = model.StatusDead
		msg.LastError = detail.FormatError()
		msg.UpdatedAt = time.Now()
		_ = w.repo.Update(msg)
		return
	}

	msg.RetryCount++
	msg.LastError = detail.FormatError()
	msg.NextRetryAt = timePtr(w.calcNextRetryTime(msg.RetryCount))
	msg.UpdatedAt = time.Now()
	_ = w.repo.Update(msg)
}

func (w *RetryWorker) calcNextRetryTime(retryCount int) time.Time {
	backoff := w.config.BackoffBase * time.Duration(1<<retryCount)
	maxBackoff := time.Minute
	if backoff > maxBackoff {
		backoff = maxBackoff
	}
	return time.Now().Add(backoff)
}

func (w *RetryWorker) doSend(ctx context.Context, adp adapter.Adapter, msg *model.Message) *model.ErrorDetail {
	var data map[string]interface{}
	if len(msg.Payload) > 0 {
		_ = json.Unmarshal(msg.Payload, &data)
	}

	reqOut, err := adp.Transform(ctx, data)
	if err != nil {
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, Message: "Transform failed: " + err.Error()}
	}

	resp, err := w.httpClient.Do(reqOut)
	if err != nil {
		return adp.ClassifyError(0, nil, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024))
	return adp.ClassifyError(resp.StatusCode, body, nil)
}

func timePtr(t time.Time) *time.Time {
	return &t
}
