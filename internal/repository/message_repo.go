package repository

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"notify-service/internal/model"
)

// MessageRepo provides data access for messages.
// Methods will be implemented in later user stories.
type MessageRepo struct {
	db *gorm.DB
}

func NewMessageRepo(db *gorm.DB) *MessageRepo {
	return &MessageRepo{db: db}
}

func (r *MessageRepo) DB() *gorm.DB {
	return r.db
}

func (r *MessageRepo) Create(msg *model.Message) error {
	err := r.db.Create(msg).Error
	if err == nil {
		return nil
	}
	if isUniqueViolation(err) {
		return ErrDuplicate
	}
	return err
}

func (r *MessageRepo) FindByBizIDAndProvider(bizID, provider string) (*model.Message, error) {
	var msg model.Message
	err := r.db.Where("biz_id = ? AND provider = ?", bizID, provider).First(&msg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

func (r *MessageRepo) Update(msg *model.Message) error {
	return r.db.Save(msg).Error
}

func (r *MessageRepo) FindRetryable(now time.Time, limit int) ([]*model.Message, error) {
	var msgs []*model.Message
	err := r.db.
		Where("status = ? AND next_retry_at <= ?", model.StatusRetrying, now).
		Order("next_retry_at asc").
		Limit(limit).
		Find(&msgs).Error
	if err != nil {
		return nil, err
	}
	return msgs, nil
}

func (r *MessageRepo) FindByMessageID(messageID string) (*model.Message, error) {
	var msg model.Message
	err := r.db.Where("message_id = ?", messageID).First(&msg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

func isUniqueViolation(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique violation")
}
