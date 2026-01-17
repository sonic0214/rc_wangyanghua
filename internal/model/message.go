package model

import (
	"time"

	"gorm.io/datatypes"
)

type MessageStatus string

const (
	StatusPending  MessageStatus = "pending"
	StatusSending  MessageStatus = "sending"
	StatusSuccess  MessageStatus = "success"
	StatusRetrying MessageStatus = "retrying"
	StatusDead     MessageStatus = "dead"
)

type Message struct {
	ID          uint           `gorm:"primaryKey"`
	MessageID   string         `gorm:"size:64;uniqueIndex"`
	BizID       string         `gorm:"size:128;not null;uniqueIndex:uk_biz_provider"`
	Provider    string         `gorm:"size:64;not null;uniqueIndex:uk_biz_provider"`
	Payload     datatypes.JSON `gorm:"type:jsonb;not null"`
	Status      MessageStatus  `gorm:"size:20;not null"`
	RetryCount  int
	NextRetryAt *time.Time
	LastError   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
