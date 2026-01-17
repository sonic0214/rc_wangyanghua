package testutil

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

type MockResponse struct {
	Status int
	Body   string
	Delay  time.Duration
}

type MockProvider struct {
	mu          sync.Mutex
	responses   []MockResponse
	defaultResp MockResponse
	server      *httptest.Server
}

func NewMockProvider(defaultResp MockResponse) *MockProvider {
	mp := &MockProvider{defaultResp: defaultResp}
	mp.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := mp.nextResponse()
		if resp.Delay > 0 {
			time.Sleep(resp.Delay)
		}
		if resp.Status == 0 {
			resp.Status = http.StatusOK
		}
		w.WriteHeader(resp.Status)
		if resp.Body != "" {
			_, _ = w.Write([]byte(resp.Body))
		}
	}))
	return mp
}

func (m *MockProvider) nextResponse() MockResponse {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.responses) == 0 {
		return m.defaultResp
	}

	resp := m.responses[0]
	m.responses = m.responses[1:]
	return resp
}

func (m *MockProvider) SetResponses(resps []MockResponse) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.responses = append([]MockResponse{}, resps...)
}

func (m *MockProvider) URL() string {
	return m.server.URL
}

func (m *MockProvider) Close() {
	m.server.Close()
}
