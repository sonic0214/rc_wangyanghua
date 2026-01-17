package adapter

import (
	"crypto/tls"
	"errors"
	"net"
	"strings"
	"testing"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestDefaultErrorClassifierHTTPStatus(t *testing.T) {
	classifier := &DefaultErrorClassifier{}

	cases := []struct {
		code      int
		retryable bool
		fatal     bool
		success   bool
	}{
		{200, false, false, true},
		{408, true, false, false},
		{429, true, false, false},
		{500, true, false, false},
		{400, false, true, false},
		{401, false, true, false},
	}

	for _, tc := range cases {
		detail := classifier.ClassifyError(tc.code, []byte("body"), nil)
		if tc.success && !detail.IsSuccess() {
			t.Fatalf("expected success for %d", tc.code)
		}
		if tc.retryable && !detail.IsRetryable() {
			t.Fatalf("expected retryable for %d", tc.code)
		}
		if tc.fatal && !detail.IsFatal() {
			t.Fatalf("expected fatal for %d", tc.code)
		}
	}
}

func TestDefaultErrorClassifierNetworkError(t *testing.T) {
	classifier := &DefaultErrorClassifier{}

	detail := classifier.ClassifyError(0, nil, timeoutErr{})
	if !detail.IsRetryable() {
		t.Fatalf("expected retryable timeout")
	}

	tlsErr := &tls.CertificateVerificationError{Err: errors.New("bad cert")}
	detail = classifier.ClassifyError(0, nil, tlsErr)
	if !detail.IsFatal() {
		t.Fatalf("expected fatal tls error")
	}

	detail = classifier.ClassifyError(0, nil, &net.DNSError{Err: "dns"})
	if !detail.IsRetryable() {
		t.Fatalf("expected retryable dns error")
	}

	detail = classifier.ClassifyError(0, nil, errors.New("x509: cert"))
	if !detail.IsFatal() {
		t.Fatalf("expected fatal cert error")
	}
	if !strings.Contains(detail.Message, "Certificate") {
		t.Fatalf("expected certificate message, got %s", detail.Message)
	}
}
