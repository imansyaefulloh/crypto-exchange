package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"

	"crypto-exchange/internal/identity"
)

type fakeIdentity struct {
	identityService // Panics if a test calls a method it didn't expect.
	registerErr     error
	verifyErr       error
}

func (f fakeIdentity) Register(context.Context, string, string) error { return f.registerErr }

func (f fakeIdentity) VerifyEmail(context.Context, string) error { return f.verifyErr }

func TestVerifyEmail_Responses(t *testing.T) {
	t.Parallel()
	for want, err := range map[int]error{200: nil, 422: identity.ErrInvalidToken, 500: errors.New("db")} {
		rec := postJSON(Deps{Identity: fakeIdentity{verifyErr: err}}, "/api/v1/auth/email/verify", `{"token":"abc"}`)
		if rec.Code != want {
			t.Errorf("error %v: status = %d, want %d", err, rec.Code, want)
		}
	}
}

func postJSON(d Deps, path, body string) *httptest.ResponseRecorder {
	d.Log, d.Metrics, d.Tracer = slog.New(slog.DiscardHandler), prometheus.NewRegistry(), noop.NewTracerProvider()
	d.PublicURL = "https://exchange.test"
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	NewHandler(d).ServeHTTP(rec, req)
	return rec
}

func TestRegister_Responses(t *testing.T) {
	t.Parallel()
	const valid = `{"email":"ana@example.com","password":"a long password"}`
	tests := []struct {
		name, body string
		err        error
		status     int
		contains   string
	}{
		{"accepted", valid, nil, 202, "check_email"},
		{"bad email", valid, identity.ErrInvalidEmail, 422, "invalid_email"},
		{"bad password", valid, identity.ErrPasswordLength, 422, "invalid_password"},
		{"our fault", valid, errors.New("db exploded"), 500, "internal"},
		{"not JSON", `{`, nil, 400, "invalid_json"},
		{"unknown field", `{"email":"a","password":"b","admin":true}`, nil, 400, "invalid_json"},
		{"two values", valid + valid, nil, 400, "invalid_json"},
		{"too large", `{"email":"` + strings.Repeat("a", 70_000) + `"}`, nil, 413, "too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := postJSON(Deps{Identity: fakeIdentity{registerErr: tt.err}}, "/api/v1/auth/register", tt.body)
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.contains) {
				t.Errorf("got %d %s, want %d with %q", rec.Code, rec.Body, tt.status, tt.contains)
			}
			if strings.Contains(rec.Body.String(), "exploded") {
				t.Error("the response reveals an internal error")
			}
		})
	}
}

func TestPosts_MustBeJSON(t *testing.T) {
	t.Parallel()
	d := Deps{Log: slog.New(slog.DiscardHandler), Metrics: prometheus.NewRegistry(), Tracer: noop.NewTracerProvider(), Identity: fakeIdentity{}, PublicURL: "https://exchange.test"}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()

	NewHandler(d).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("status = %d, want 415", rec.Code)
	}
}
