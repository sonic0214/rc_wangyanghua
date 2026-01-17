package adapter

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"

	"notify-service/internal/model"
)

// DefaultErrorClassifier provides generic HTTP/network error classification.
type DefaultErrorClassifier struct{}

func (c *DefaultErrorClassifier) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	if err != nil {
		return c.classifyNetworkError(err)
	}
	return c.classifyHTTPStatus(statusCode, responseBody)
}

func (c *DefaultErrorClassifier) classifyNetworkError(err error) *model.ErrorDetail {
	errMsg := err.Error()

	var tlsErr *tls.CertificateVerificationError
	if errors.As(err, &tlsErr) {
		return &model.ErrorDetail{
			Category: model.ErrorCategoryFatal,
			Message:  "TLS certificate verification failed: " + errMsg,
		}
	}

	if strings.Contains(errMsg, "certificate") || strings.Contains(errMsg, "x509") {
		return &model.ErrorDetail{
			Category: model.ErrorCategoryFatal,
			Message:  "Certificate error: " + errMsg,
		}
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return &model.ErrorDetail{
				Category: model.ErrorCategoryRetryable,
				Message:  "Network timeout: " + errMsg,
			}
		}
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &model.ErrorDetail{
			Category: model.ErrorCategoryRetryable,
			Message:  "DNS error: " + errMsg,
		}
	}

	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return &model.ErrorDetail{
			Category: model.ErrorCategoryRetryable,
			Message:  "Network error: " + errMsg,
		}
	}

	return &model.ErrorDetail{
		Category: model.ErrorCategoryRetryable,
		Message:  "Unknown network error: " + errMsg,
	}
}

func (c *DefaultErrorClassifier) classifyHTTPStatus(statusCode int, responseBody []byte) *model.ErrorDetail {
	bodyStr := truncateBody(responseBody, model.MaxErrorBodyLen)

	switch {
	case statusCode >= 200 && statusCode < 300:
		return &model.ErrorDetail{Category: model.ErrorCategorySuccess, StatusCode: statusCode}
	case statusCode == 408:
		return &model.ErrorDetail{Category: model.ErrorCategoryRetryable, StatusCode: statusCode, Message: "Request timeout", ResponseBody: bodyStr}
	case statusCode == 429:
		return &model.ErrorDetail{Category: model.ErrorCategoryRetryable, StatusCode: statusCode, Message: "Rate limited by downstream", ResponseBody: bodyStr}
	case statusCode >= 500 && statusCode < 600:
		return &model.ErrorDetail{Category: model.ErrorCategoryRetryable, StatusCode: statusCode, Message: fmt.Sprintf("Server error: HTTP %d", statusCode), ResponseBody: bodyStr}
	case statusCode == 400:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Bad request - check request format", ResponseBody: bodyStr}
	case statusCode == 401:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Unauthorized - check API credentials", ResponseBody: bodyStr}
	case statusCode == 403:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Forbidden - insufficient permissions", ResponseBody: bodyStr}
	case statusCode == 404:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Not found - check endpoint URL", ResponseBody: bodyStr}
	case statusCode == 405:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Method not allowed", ResponseBody: bodyStr}
	case statusCode == 409:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Conflict - resource state conflict", ResponseBody: bodyStr}
	case statusCode == 413:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Payload too large", ResponseBody: bodyStr}
	case statusCode == 422:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: "Validation failed - check request data", ResponseBody: bodyStr}
	case statusCode >= 400 && statusCode < 500:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: fmt.Sprintf("Client error: HTTP %d", statusCode), ResponseBody: bodyStr}
	default:
		return &model.ErrorDetail{Category: model.ErrorCategoryFatal, StatusCode: statusCode, Message: fmt.Sprintf("Unexpected status: HTTP %d", statusCode), ResponseBody: bodyStr}
	}
}

func truncateBody(body []byte, maxLen int) string {
	if len(body) == 0 {
		return ""
	}
	if len(body) <= maxLen {
		return string(body)
	}
	return string(body[:maxLen]) + "...(truncated)"
}
