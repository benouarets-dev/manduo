package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func scrape(t *testing.T, reg *prometheus.Registry) string {
	t.Helper()
	response := httptest.NewRecorder()
	promhttp.HandlerFor(reg, promhttp.HandlerOpts{}).ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	if response.Code != 200 {
		t.Fatalf("scrape: %d %s", response.Code, response.Body)
	}
	return response.Body.String()
}

func TestHTTPMetricsKeepRouteTemplatesAndFlushing(t *testing.T) {
	reg := prometheus.NewRegistry()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events/{id}", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("SSE lost the Flusher interface")
			return
		}
		_, _ = io.WriteString(w, "data: ready\n\n")
		flusher.Flush()
	})
	handler := InstrumentHTTP(reg, mux)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/events/customer-secret?token=private", nil))
	if !rec.Flushed || rec.Code != 200 {
		t.Fatalf("stream: %d, flushed=%t", rec.Code, rec.Flushed)
	}
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/unknown-secret", nil))
	text := scrape(t, reg)
	for _, want := range []string{
		`manduo_http_requests_total{route="GET /events/{id}",status="200"} 1`,
		`manduo_http_requests_total{route="unmatched",status="404"} 1`,
		`manduo_http_request_duration_seconds_count{route="GET /events/{id}"} 1`,
		`manduo_http_requests_in_flight 0`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(text, "secret") || strings.Contains(text, "token") {
		t.Fatal("request path or query leaked into metrics")
	}
}

func TestWorkerMetricsSeparatePollsFromOutcomes(t *testing.T) {
	reg := prometheus.NewRegistry()
	worker := NewWorker(reg)
	worker.Cycle("webhook", false, nil)
	worker.Cycle("webhook", true, nil)
	worker.Cycle("webhook", false, errors.New("database unavailable"))
	worker.Outcome("webhook", "retry")
	ok := true
	reg.MustRegister(NewWebhookBacklog(func(context.Context) (int64, float64, error) {
		if !ok {
			return 0, 0, fmt.Errorf("database unavailable")
		}
		return 3, 45, nil
	}))
	text := scrape(t, reg)
	for _, want := range []string{
		`manduo_worker_cycles_total{queue="webhook",result="idle"} 1`,
		`manduo_worker_cycles_total{queue="webhook",result="worked"} 1`,
		`manduo_worker_cycles_total{queue="webhook",result="error"} 1`,
		`manduo_worker_jobs_total{queue="webhook",result="retry"} 1`,
		`manduo_webhook_due 3`,
		`manduo_webhook_oldest_due_seconds 45`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	ok = false
	text = scrape(t, reg)
	if !strings.Contains(text, "manduo_webhook_backlog_query_success 0") || strings.Contains(text, "manduo_webhook_due") {
		t.Fatal("a failed queue query looked like an empty queue")
	}
}
