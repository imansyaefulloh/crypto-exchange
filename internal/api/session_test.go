package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"

	"crypto-exchange/internal/identity"
)

func (f fakeIdentity) Login(_ context.Context, _, password string) (string, error) {
	if password == "right" {
		return "good-token", nil
	}
	return "", identity.ErrBadLogin
}

func (f fakeIdentity) Logout(context.Context, string) error { return nil }

func (f fakeIdentity) ResetPassword(context.Context, string, string) error { return nil }

func (f fakeIdentity) UserBySession(_ context.Context, token string) (identity.User, error) {
	switch token {
	case "good-token":
		return identity.User{Email: "ana@example.com", Verified: true}, nil
	case "admin":
		return identity.User{ID: ana, Email: "root@example.com", Verified: true, Admin: true}, nil
	case "unverified":
		return identity.User{Email: "ben@example.com"}, nil
	case "redis-down":
		return identity.User{}, identity.ErrUnavailable
	}
	return identity.User{}, identity.ErrNoSession
}

// send makes one request to the complete API. edit can change it first.
func send(method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	return sendTo(testDeps(), method, path, body, edit)
}

// testDeps returns harmless replacements for everything outside this package.
func testDeps() Deps {
	return Deps{
		Log: slog.New(slog.DiscardHandler), Metrics: prometheus.NewRegistry(), Tracer: noop.NewTracerProvider(),
		PingDB: databaseUp, Identity: fakeIdentity{}, Accounts: fakeAccounts{}, Trading: fakeTrading{}, Candles: fakeCandles{}, Admin: fakeAdmin{}, PublicURL: "https://exchange.test", Limiter: fakeLimiter{},
		Live: http.NotFoundHandler(), SessionsChanged: func(context.Context) {},
	}
}

func sendTo(d Deps, method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if edit != nil {
		edit(req)
	}
	rec := httptest.NewRecorder()
	d.Metrics = prometheus.NewRegistry() // NewHandler can register only once.
	NewHandler(d).ServeHTTP(rec, req)
	return rec
}

func withSession(token string) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token}) }
}

func TestLogin_SetsAProtectedCookie(t *testing.T) {
	t.Parallel()

	rec := send("POST", "/api/v1/auth/login", `{"email":"ana@example.com","password":"right"}`, nil)

	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("status %d, cookies %v", rec.Code, cookies)
	}
	c := cookies[0]
	if c.Value != "good-token" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 7*24*3600 {
		t.Errorf("unexpected cookie: %+v", c)
	}
	// JavaScript can read the body but not the cookie, so the token stays out.
	if strings.Contains(rec.Body.String(), "good-token") {
		t.Error("the response body contains the session token")
	}
}

func TestLogin_RejectsAWrongPassword(t *testing.T) {
	t.Parallel()
	rec := send("POST", "/api/v1/auth/login", `{"email":"ana@example.com","password":"wrong"}`, nil)
	if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
		t.Errorf("status %d, cookies %v", rec.Code, rec.Result().Cookies())
	}
}

func TestMe_NeedsASession(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(*http.Request)
		want int
	}{
		{"no cookie", nil, 401},
		{"old cookie", withSession("expired"), 401},
		{"Redis down", withSession("redis-down"), 503},
		{"logged in", withSession("good-token"), 200},
	}
	for _, tt := range tests {
		if rec := send("GET", "/api/v1/me", "", tt.edit); rec.Code != tt.want {
			t.Errorf("%s: status = %d, want %d", tt.name, rec.Code, tt.want)
		}
	}
}

func TestLogout_RemovesTheCookie(t *testing.T) {
	t.Parallel()
	rec := send("POST", "/api/v1/auth/logout", "", withSession("good-token"))
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusNoContent || len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Errorf("status %d, cookies %v", rec.Code, cookies)
	}
}

func TestChanges_FromOtherWebsitesAreRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(*http.Request)
		want int
	}{
		{"another website", func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Origin", "https://evil.test")
		}, 403},
		{"an old browser on another website", func(r *http.Request) { r.Header.Set("Origin", "https://evil.test") }, 403},
		{"our website", func(r *http.Request) { r.Header.Set("Origin", "https://exchange.test") }, 204},
		{"not a browser", nil, 204},
	}
	for _, tt := range tests {
		if rec := send("POST", "/api/v1/auth/logout", "", tt.edit); rec.Code != tt.want {
			t.Errorf("%s: status = %d, want %d", tt.name, rec.Code, tt.want)
		}
	}
}
