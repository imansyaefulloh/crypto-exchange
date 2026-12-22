package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"crypto-exchange/internal/platform"
)

// observed returns a handler wrapped in the real middleware, plus its log and
// metrics.
func observed(t *testing.T, pattern string, h http.HandlerFunc) (http.Handler, *bytes.Buffer, *prometheus.Registry) {
	t.Helper()
	var log bytes.Buffer
	reg := prometheus.NewRegistry()
	tracer := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tracer.Shutdown(t.Context()) })
	r := newRouter(Deps{Log: platform.NewLogger(&log, "api"), Metrics: reg, Tracer: tracer})
	r.Get(pattern, h)
	return r, &log, reg
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestMiddleware_LogsOneLinePerRequest(t *testing.T) {
	t.Parallel()
	h, log, _ := observed(t, "/users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	get(h, "/users/42?token=hidden")

	if n := strings.Count(log.String(), "\n"); n != 1 {
		t.Fatalf("got %d log lines, want 1: %s", n, log)
	}
	var line map[string]any
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["status"] != float64(http.StatusTeapot) || line["method"] != "GET" || line["route"] != "/users/{id}" {
		t.Errorf("unexpected log line: %s", log)
	}
	for _, key := range []string{"duration_ms", "trace_id"} {
		if line[key] == nil {
			t.Errorf("log line has no %s: %s", key, log)
		}
	}
	// Query strings can contain email tokens.
	if strings.Contains(log.String(), "hidden") {
		t.Error("the log contains the query string")
	}
}

func TestMiddleware_KeepsSecretsOutOfTelemetry(t *testing.T) {
	t.Parallel()
	const secret = "s3cret"
	var log bytes.Buffer
	spans, reg := tracetest.NewInMemoryExporter(), prometheus.NewRegistry()
	tracer := platform.NewTracer("api", spans, 100)
	r := newRouter(Deps{Log: platform.NewLogger(&log, "api"), Metrics: reg, Tracer: tracer})
	r.Post("/reset/{token}", func(http.ResponseWriter, *http.Request) {})
	r.Get("/readyz", func(http.ResponseWriter, *http.Request) {})
	get(r, "/readyz") // Health checks aren't worth a trace.

	for _, path := range []string{"/reset/", "/unknown/"} {
		req := httptest.NewRequest(http.MethodPost, path+secret+"?token="+secret+"&email=ana@example.com",
			strings.NewReader(`{"email":"ana@example.com","password":"`+secret+`"}`))
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		req.Header.Set("Authorization", secret)
		req.Header.Set("User-Agent", secret)
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		r.ServeHTTP(httptest.NewRecorder(), req)
	}
	if err := tracer.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}

	if len(spans.GetSpans()) != 2 {
		t.Fatalf("got %d spans, want one per request", len(spans.GetSpans()))
	}
	if name := spans.GetSpans()[0].Name; name != "POST /reset/{token}" {
		t.Errorf("span name = %q, want the route", name)
	}
	for where, text := range map[string]string{
		"logs": log.String(), "traces": fmt.Sprintf("%+v", spans.GetSpans()), "metrics": fmt.Sprint(families),
	} {
		for _, private := range []string{secret, "ana@example.com", "203.0.113.7"} {
			if strings.Contains(text, private) {
				t.Errorf("%s contain %q", where, private)
			}
		}
	}
}

func TestMiddleware_CountsRequestsByRoute(t *testing.T) {
	t.Parallel()
	h, _, reg := observed(t, "/users/{id}", func(http.ResponseWriter, *http.Request) {})

	get(h, "/users/1")
	get(h, "/users/2")
	get(h, "/scan-1")
	get(h, "/scan-2")

	// The route is a label, not the path. Otherwise every user id or random
	// path would create a new series and fill Prometheus.
	want := `
		# HELP http_requests_total Requests answered.
		# TYPE http_requests_total counter
		http_requests_total{method="GET",route="/users/{id}",status="200"} 2
		http_requests_total{method="GET",route="unmatched",status="404"} 2
	`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "http_requests_total"); err != nil {
		t.Error(err)
	}
}

func TestMiddleware_TurnsAPanicIntoAnError(t *testing.T) {
	t.Parallel()
	h, log, _ := observed(t, "/boom", func(http.ResponseWriter, *http.Request) { panic("secret detail") })

	rec := get(h, "/boom")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret detail") {
		t.Error("the response reveals the panic")
	}
	if !strings.Contains(log.String(), "secret detail") {
		t.Error("the log doesn't mention the panic")
	}
}

func TestErrors_HaveOneShape(t *testing.T) {
	t.Parallel()
	h, _, _ := observed(t, "/users/{id}", func(http.ResponseWriter, *http.Request) {})

	rec := get(h, "/nope")

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			TraceID string `json:"trace_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if rec.Code != http.StatusNotFound || body.Error.Code != "not_found" ||
		body.Error.Message == "" || len(body.Error.TraceID) != 32 {
		t.Errorf("status %d, body %s", rec.Code, rec.Body)
	}
}

func TestMiddleware_SkipsHealthyProbesInTheLog(t *testing.T) {
	t.Parallel()
	h, log, _ := observed(t, "/healthz", func(http.ResponseWriter, *http.Request) {})

	get(h, "/healthz")

	if log.Len() != 0 {
		t.Errorf("a healthy probe was logged: %s", log)
	}
}
