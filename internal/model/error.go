package model

import (
	"fmt"
	"strings"
)

// MaxErrorBodyLen limits stored error response size.
const MaxErrorBodyLen = 500

// ErrorCategory indicates retryability.
type ErrorCategory int

const (
	ErrorCategorySuccess ErrorCategory = iota
	ErrorCategoryRetryable
	ErrorCategoryFatal
)

func (c ErrorCategory) String() string {
	switch c {
	case ErrorCategorySuccess:
		return "success"
	case ErrorCategoryRetryable:
		return "retryable"
	case ErrorCategoryFatal:
		return "fatal"
	default:
		return "unknown"
	}
}

// ErrorDetail describes error for storage/logging.
type ErrorDetail struct {
	Category     ErrorCategory
	StatusCode   int
	Message      string
	ResponseBody string
}

func (e *ErrorDetail) FormatError() string {
	var sb strings.Builder
	if e.StatusCode > 0 {
		sb.WriteString(fmt.Sprintf("[HTTP %d] ", e.StatusCode))
	}

	sb.WriteString(e.Message)

	body := e.ResponseBody
	if len(body) > MaxErrorBodyLen {
		body = body[:MaxErrorBodyLen] + "...(truncated)"
	}
	if body != "" {
		sb.WriteString(" | Response: ")
		sb.WriteString(body)
	}

	return sb.String()
}

func (e *ErrorDetail) IsSuccess() bool {
	return e.Category == ErrorCategorySuccess
}

func (e *ErrorDetail) IsRetryable() bool {
	return e.Category == ErrorCategoryRetryable
}

func (e *ErrorDetail) IsFatal() bool {
	return e.Category == ErrorCategoryFatal
}
