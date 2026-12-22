package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestHealthz_ReturnsOKAsJSON(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	testAPI(databaseUp).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	// A cached answer could hide a server that has stopped working.
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body, err)
	}
	if body["status"] != "ok" {
		t.Errorf("status field = %q, want ok", body["status"])
	}
}

// testAPI returns the complete API with only the database check replaced.
func testAPI(pingDB func(context.Context) error) http.Handler {
	return NewHandler(Deps{
		Log:       slog.New(slog.DiscardHandler),
		Metrics:   prometheus.NewRegistry(),
		Tracer:    noop.NewTracerProvider(),
		PingDB:    pingDB,
		PublicURL: "https://exchange.test",
	})
}

func databaseUp(context.Context) error { return nil }

func TestHealthz_IgnoresTheDatabase(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	databaseDown := func(context.Context) error { return errors.New("down") }

	testAPI(databaseDown).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadyz_ReportsWhetherTheDatabaseAnswers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		ping     func(context.Context) error
		wantCode int
		wantBody string
	}{
		{"database up", databaseUp, http.StatusOK, `{"status":"ok"}`},
		{
			"database down",
			func(context.Context) error { return errors.New("dial db-host:5432: refused") },
			http.StatusServiceUnavailable,
			// The cause belongs in the log, not in a public response.
			`{"status":"unavailable"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()

			testAPI(tt.ping).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// A database that accepts connections but never answers must not make the
// readiness check hang as well.
func TestReadyz_LimitsHowLongItWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stuck := func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}
		rec := httptest.NewRecorder()
		start := time.Now()

		testAPI(stuck).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if waited := time.Since(start); waited != readyTimeout {
			t.Errorf("waited %v, want %v", waited, readyTimeout)
		}
	})
}

func TestHandler_RejectsOtherRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, method, path string
		want               int
	}{
		{"wrong method", http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/nope", http.StatusNotFound},
		{"longer path", http.MethodGet, "/healthz/extra", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()

			testAPI(databaseUp).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.want {
				t.Errorf("%s %s: status = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
			}
		})
	}
}
