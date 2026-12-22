package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"crypto-exchange/internal/ratelimit"
)

func TestClientIP(t *testing.T) {
	t.Parallel()
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct{ name, remote, forwarded, want string }{
		{"direct", "203.0.113.5:1234", "", "203.0.113.5"},
		{"forged by a stranger", "203.0.113.5:1234", "1.2.3.4", "203.0.113.5"},
		{"through our proxy", "10.0.0.2:1234", "203.0.113.5", "203.0.113.5"},
		{"forged through our proxy", "10.0.0.2:1234", "1.2.3.4, 203.0.113.5", "203.0.113.5"},
		{"through two proxies", "10.0.0.2:1234", "203.0.113.5, 10.0.0.9", "203.0.113.5"},
		{"nonsense from the proxy", "10.0.0.2:1234", "nonsense", "10.0.0.2"},
		{"only proxies", "10.0.0.2:1234", "10.0.0.9", "10.0.0.9"},
		// One home connection usually owns a whole /64 of IPv6 addresses.
		{"IPv6", "[2001:db8:1:2:3:4:5:6]:1234", "", "2001:db8:1:2::"},
		{"IPv4 written as IPv6", "[::ffff:203.0.113.5]:1234", "", "203.0.113.5"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tt.remote
		if tt.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tt.forwarded)
		}
		if got := clientIP(r, trusted); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
}

type fakeLimiter struct {
	refuse string // the name of the rule that refuses
	err    error
}

func (f fakeLimiter) Allow(_ context.Context, rule ratelimit.Rule, _ string) (bool, time.Duration, error) {
	return rule.Name != f.refuse && f.err == nil, 1500 * time.Millisecond, f.err
}

func TestLimits_OnTheRightRoutes(t *testing.T) {
	t.Parallel()
	const login = `{"email":"ana@example.com","password":"right"}`
	down := errors.New("redis is down")
	tests := []struct {
		name, method, path, body string
		limiter                  fakeLimiter
		want                     int
	}{
		{"login per address", "POST", "/auth/login", login, fakeLimiter{refuse: "login-ip"}, 429},
		{"login per email", "POST", "/auth/login", login, fakeLimiter{refuse: "login-email"}, 429},
		{"register", "POST", "/auth/register", login, fakeLimiter{refuse: "register-ip"}, 429},
		{"resend per address", "POST", "/auth/email/resend", `{"email":"a@b.co"}`, fakeLimiter{refuse: "resend-ip"}, 429},
		{"resend per email", "POST", "/auth/email/resend", `{"email":"a@b.co"}`, fakeLimiter{refuse: "resend-email"}, 429},
		{"forgot per address", "POST", "/auth/password/forgot", `{"email":"a@b.co"}`, fakeLimiter{refuse: "password-ip"}, 429},
		{"forgot per email", "POST", "/auth/password/forgot", `{"email":"a@b.co"}`, fakeLimiter{refuse: "password-email"}, 429},
		{"reset per address", "POST", "/auth/password/reset", `{"token":"a","password":"b"}`, fakeLimiter{refuse: "password-ip"}, 429},
		{"everything else", "GET", "/me", "", fakeLimiter{refuse: "general-ip"}, 429},
		{"login without Redis", "POST", "/auth/login", login, fakeLimiter{err: down}, 503},
		{"public data without Redis", "GET", "/nothing-here", "", fakeLimiter{err: down}, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := testDeps()
			d.Limiter = tt.limiter
			rec := sendTo(d, tt.method, "/api/v1"+tt.path, tt.body, nil)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "2" {
				t.Errorf("Retry-After = %q, want 2 (rounded up)", rec.Header().Get("Retry-After"))
			}
		})
	}
}
