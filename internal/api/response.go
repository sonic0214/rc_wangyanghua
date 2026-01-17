package api

import "time"

type NotifyResponse struct {
	Status         string `json:"status"`
	MessageID      string `json:"message_id"`
	OriginalStatus string `json:"original_status,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

type StatusResponse struct {
	MessageID  string                 `json:"message_id"`
	Provider   string                 `json:"provider"`
	BizID      string                 `json:"biz_id"`
	Status     string                 `json:"status"`
	Data       map[string]interface{} `json:"data,omitempty"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
	RetryCount int                    `json:"retry_count"`
	LastError  string                 `json:"last_error,omitempty"`
}
