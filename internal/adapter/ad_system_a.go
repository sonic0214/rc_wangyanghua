package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"notify-service/internal/model"
)

// AdSystemAAdapter converts payloads for ad-system-a.
type AdSystemAAdapter struct {
	baseURL    string
	apiKey     string
	classifier *DefaultErrorClassifier
}

func NewAdSystemAAdapter(baseURL, apiKey string) *AdSystemAAdapter {
	return &AdSystemAAdapter{
		baseURL:    baseURL,
		apiKey:     apiKey,
		classifier: &DefaultErrorClassifier{},
	}
}

func (a *AdSystemAAdapter) Name() string {
	return "ad-system-a"
}

func (a *AdSystemAAdapter) Transform(ctx context.Context, data map[string]interface{}) (*http.Request, error) {
	payload := map[string]interface{}{
		"user_id": data["user_id"],
		"event":   data["event"],
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/callback", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", a.apiKey)

	return req, nil
}

func (a *AdSystemAAdapter) ClassifyError(statusCode int, responseBody []byte, err error) *model.ErrorDetail {
	// Provider-specific error handling can be added here.
	return a.classifier.ClassifyError(statusCode, responseBody, err)
}
