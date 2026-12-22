package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// public lists every route that works without a login. Think twice before you
// add one.
var public = []string{
	"GET /healthz", "GET /readyz",
	"POST /api/v1/auth/register", "POST /api/v1/auth/login", "POST /api/v1/auth/logout",
	"POST /api/v1/auth/email/verify", "POST /api/v1/auth/email/resend",
	"POST /api/v1/auth/password/forgot", "POST /api/v1/auth/password/reset",
	"GET /api/v1/markets", "GET /api/v1/markets/{symbol}/book", "GET /api/v1/markets/{symbol}/funding",
	"GET /api/v1/markets/{symbol}/trades", "GET /api/v1/markets/{symbol}/candles",
}

// The test asks the router for its routes, so it also covers those that somebody
// adds later and forgets to protect.
func TestRoutes_NeedALogin(t *testing.T) {
	t.Parallel()
	handler := NewHandler(testDeps())
	inner, _ := handler.(*http.ServeMux).Handler(httptest.NewRequest("GET", "/api/v1/me", nil))
	routes, ok := inner.(chi.Routes)
	if !ok {
		t.Fatalf("the routes are in a %T", inner)
	}
	private := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if slices.Contains(public, method+" "+route) {
			return nil
		}
		private++
		path := strings.NewReplacer("{symbol}", "BTC", "{id}", orderID.String()).Replace(route)
		for _, token := range []string{"", "expired"} {
			req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			withSession(token)(req)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with the session %q: status %d, want 401", method, route, token, rec.Code)
			}
		}
		return nil
	})
	if err != nil || private < 15 {
		t.Errorf("checked only %d private routes, error %v", private, err)
	}
}

func TestResponses_HaveProtectiveHeaders(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/api/v1/account", "/api/v1/markets", "/api/v1/nothing", "/healthz"} {
		header := send("GET", path, "", withSession("good-token")).Header()
		for name, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"Cache-Control":           "no-store",
			"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		} {
			if got := header.Get(name); got != want {
				t.Errorf("%s: %s is %q, want %q", path, name, got, want)
			}
		}
	}
}
