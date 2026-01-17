package benchmark

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"notify-service/internal/config"
	"notify-service/internal/httpclient"
)

func BenchmarkHTTPClientReuse(b *testing.B) {
	var conns int64

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.Config.ConnState = func(c net.Conn, state http.ConnState) {
		if state == http.StateNew {
			atomic.AddInt64(&conns, 1)
		}
	}
	srv.Start()
	defer srv.Close()

	cfg := config.HTTPClientConfig{
		Timeout:             2 * time.Second,
		DialTimeout:         2 * time.Second,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		MaxConnsPerHost:     100,
		IdleConnTimeout:     30 * time.Second,
	}
	client := httpclient.NewHTTPClient(cfg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := client.Get(srv.URL)
		if err != nil {
			b.Fatalf("request failed: %v", err)
		}
		_ = resp.Body.Close()
	}
	b.ReportMetric(float64(conns)/float64(b.N), "conns/op")
}
