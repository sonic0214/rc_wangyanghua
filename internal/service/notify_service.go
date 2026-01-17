package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"notify-service/internal/adapter"
	"notify-service/internal/config"
	"notify-service/internal/middleware"
	"notify-service/internal/model"
	"notify-service/internal/repository"
)

var (
	ErrProviderNotFound = errors.New("provider not found")
	ErrBizIDRequired    = errors.New("biz_id is required")
	ErrMessageNotFound  = errors.New("message not found")
)

// NotifyService provides core notification logic.
type NotifyService struct {
	registry       *adapter.Registry
	repo           *repository.MessageRepo
	rateLimiter    *middleware.RateLimiter
	circuitBreaker *middleware.CircuitBreaker
	httpClient     *http.Client
	config         *config.RetryConfig
}

type NotifyRequest struct {
	Provider string
	BizID    string
	Data     map[string]interface{}
}

type NotifyResponse struct {
	Status         string
	MessageID      string
	OriginalStatus string
	Reason         string
}

func NewNotifyService(
	registry *adapter.Registry,
	repo *repository.MessageRepo,
	rateLimiter *middleware.RateLimiter,
	circuitBreaker *middleware.CircuitBreaker,
	httpClient *http.Client,
	cfg *config.RetryConfig,
) *NotifyService {
	return &NotifyService{
		registry:       registry,
		repo:           repo,
		rateLimiter:    rateLimiter,
		circuitBreaker: circuitBreaker,
		httpClient:     httpClient,
		config:         cfg,
	}
}

func (s *NotifyService) SendNotify(ctx context.Context, req *NotifyRequest) (*NotifyResponse, error) {
	if req.BizID == "" {
		return nil, ErrBizIDRequired
	}

	adp := s.registry.Get(req.Provider)
	if adp == nil {
		return nil, ErrProviderNotFound
	}

	existing, err := s.repo.FindByBizIDAndProvider(req.BizID, req.Provider)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &NotifyResponse{
			Status:         "duplicate",
			MessageID:      existing.MessageID,
			OriginalStatus: string(existing.Status),
		}, nil
	}

	payload, err := json.Marshal(req.Data)
	if err != nil {
		return nil, err
	}

	msg := &model.Message{
		MessageID: uuid.NewString(),
		BizID:     req.BizID,
		Provider:  req.Provider,
		Payload:   datatypes.JSON(payload),
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := s.repo.Create(msg); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			existing, findErr := s.repo.FindByBizIDAndProvider(req.BizID, req.Provider)
			if findErr != nil {
				return nil, findErr
			}
			if existing != nil {
				return &NotifyResponse{
					Status:         "duplicate",
					MessageID:      existing.MessageID,
					OriginalStatus: string(existing.Status),
				}, nil
			}
		}
		return nil, err
	}

	if !s.circuitBreaker.Allow(req.Provider) {
		msg.Status = model.StatusRetrying
		msg.LastError = "circuit breaker open"
		msg.NextRetryAt = timePtr(time.Now().Add(s.config.BackoffBase))
		msg.UpdatedAt = time.Now()
		_ = s.repo.Update(msg)
		return &NotifyResponse{Status: string(model.StatusRetrying), MessageID: msg.MessageID}, nil
	}

	if !s.rateLimiter.Allow(req.Provider) {
		msg.Status = model.StatusRetrying
		msg.LastError = "rate limited"
		msg.NextRetryAt = timePtr(time.Now().Add(s.config.BackoffBase))
		msg.UpdatedAt = time.Now()
		_ = s.repo.Update(msg)
		return &NotifyResponse{Status: string(model.StatusRetrying), MessageID: msg.MessageID}, nil
	}

	msg.Status = model.StatusSending
	msg.UpdatedAt = time.Now()
	_ = s.repo.Update(msg)

	result := s.sendWithRetry(ctx, adp, msg, s.config.MaxImmediateRetries)

	msg.Status = result.Status
	msg.LastError = result.Error
	msg.UpdatedAt = time.Now()
	if result.Status == model.StatusRetrying {
		msg.NextRetryAt = timePtr(time.Now().Add(s.config.BackoffBase))
	}
	_ = s.repo.Update(msg)

	if result.Status == model.StatusSuccess {
		s.circuitBreaker.RecordSuccess(req.Provider)
	} else if result.Status == model.StatusRetrying {
		s.circuitBreaker.RecordFailure(req.Provider)
	}

	return &NotifyResponse{Status: string(result.Status), MessageID: msg.MessageID, Reason: result.Error}, nil
}

func (s *NotifyService) GetStatus(_ context.Context, messageID string) (*model.Message, error) {
	if messageID == "" {
		return nil, ErrMessageNotFound
	}
	msg, err := s.repo.FindByMessageID(messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		return nil, ErrMessageNotFound
	}
	return msg, nil
}

type sendResult struct {
	Status model.MessageStatus
	Error  string
}

func (s *NotifyService) sendWithRetry(ctx context.Context, adp adapter.Adapter, msg *model.Message, maxRetries int) sendResult {
	var lastDetail *model.ErrorDetail

	for i := 0; i <= maxRetries; i++ {
		detail := s.doSend(ctx, adp, msg)

		if detail.IsSuccess() {
			return sendResult{Status: model.StatusSuccess}
		}

		lastDetail = detail

		if detail.IsFatal() {
			return sendResult{Status: model.StatusDead, Error: detail.FormatError()}
		}

		if i < maxRetries {
			continue
		}
	}

	return sendResult{Status: model.StatusRetrying, Error: lastDetail.FormatError()}
}

func (s *NotifyService) doSend(ctx context.Context, adp adapter.Adapter, msg *model.Message) *model.ErrorDetail {
	reqOut, err := adp.Transform(ctx, msgPayloadToMap(msg.Payload))
	if err != nil {
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, Message: "Transform failed: " + err.Error()}
	}

	resp, err := s.httpClient.Do(reqOut)
	if err != nil {
		return adp.ClassifyError(0, nil, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 10*1024))
	return adp.ClassifyError(resp.StatusCode, body, nil)
}

func msgPayloadToMap(payload datatypes.JSON) map[string]interface{} {
	if len(payload) == 0 {
		return map[string]interface{}{}
	}
	var data map[string]interface{}
	_ = json.Unmarshal(payload, &data)
	if data == nil {
		return map[string]interface{}{}
	}
	return data
}

func timePtr(t time.Time) *time.Time {
	return &t
}
