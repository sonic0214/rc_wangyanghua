package model

import (
	"strings"
	"testing"
)

func TestErrorDetailFormatError(t *testing.T) {
	longBody := strings.Repeat("a", MaxErrorBodyLen+10)
	detail := &ErrorDetail{
		Category:     ErrorCategoryRetryable,
		StatusCode:   500,
		Message:      "Server error",
		ResponseBody: longBody,
	}

	formatted := detail.FormatError()
	if !strings.Contains(formatted, "[HTTP 500]") {
		t.Fatalf("expected status code in format, got %s", formatted)
	}
	if !strings.Contains(formatted, "Server error") {
		t.Fatalf("expected message in format")
	}
	if !strings.Contains(formatted, "(truncated)") {
		t.Fatalf("expected truncated body in format")
	}
}
