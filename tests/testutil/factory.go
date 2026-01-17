package testutil

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"notify-service/internal/model"
)

type MessageOption func(*model.Message)

func NewMessage(opts ...MessageOption) *model.Message {
	msg := &model.Message{
		MessageID: uuid.NewString(),
		BizID:     uuid.NewString(),
		Provider:  "provider",
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	for _, opt := range opts {
		opt(msg)
	}
	return msg
}

func WithStatus(status model.MessageStatus) MessageOption {
	return func(m *model.Message) { m.Status = status }
}

func WithProvider(provider string) MessageOption {
	return func(m *model.Message) { m.Provider = provider }
}

func WithBizID(bizID string) MessageOption {
	return func(m *model.Message) { m.BizID = bizID }
}

func WithPayload(payload datatypes.JSON) MessageOption {
	return func(m *model.Message) { m.Payload = payload }
}

func WithRetrying(nextRetryAt time.Time, retryCount int) MessageOption {
	return func(m *model.Message) {
		m.Status = model.StatusRetrying
		m.NextRetryAt = &nextRetryAt
		m.RetryCount = retryCount
	}
}
