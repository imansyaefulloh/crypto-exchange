package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"crypto-exchange/internal/ratelimit"
)

// The limits from section 7 of the spec.
var (
	limitGeneral       = ratelimit.Rule{Name: "general-ip", Burst: 40, Refill: time.Second / 20}
	limitRegister      = ratelimit.Rule{Name: "register-ip", Burst: 5, Refill: time.Hour / 5}
	limitLoginIP       = ratelimit.Rule{Name: "login-ip", Burst: 5, Refill: time.Minute / 5}
	limitLoginEmail    = ratelimit.Rule{Name: "login-email", Burst: 10, Refill: time.Hour / 10}
	limitResendIP      = ratelimit.Rule{Name: "resend-ip", Burst: 10, Refill: time.Hour / 10}
	limitResendEmail   = ratelimit.Rule{Name: "resend-email", Burst: 3, Refill: time.Hour / 3}
	limitPasswordIP    = ratelimit.Rule{Name: "password-ip", Burst: 10, Refill: time.Hour / 10}
	limitOrder         = ratelimit.Rule{Name: "order-user", Burst: 20, Refill: time.Second / 10}
	limitCancel        = ratelimit.Rule{Name: "cancel-user", Burst: 40, Refill: time.Second / 20}
	limitPasswordEmail = ratelimit.Rule{Name: "password-email", Burst: 3, Refill: time.Hour / 3}
)

type limiter interface {
	Allow(ctx context.Context, rule ratelimit.Rule, key string) (ok bool, wait time.Duration, err error)
}

type limits struct {
	limiter limiter
	trusted []netip.Prefix
	log     *slog.Logger
}

// check takes one token. When it returns false, it has already answered the
// request. It refuses everything while Redis is down, because sensitive routes
// must not run without limits.
func (l limits) check(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule, key string) bool {
	ok, wait, err := l.limiter.Allow(r.Context(), rule, key)
	if err != nil {
		l.log.ErrorContext(r.Context(), "rate limiter unavailable", "rule", rule.Name, "error", err)
		writeUnavailable(w, r)
		return false
	}
	if !ok {
		refuse(w, r, wait)
	}
	return ok
}

func (l limits) checkIP(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule) bool {
	return l.check(w, r, rule, clientIP(r, l.trusted))
}

// checkEmail stores a hash, so that Redis doesn't hold a list of addresses.
func (l limits) checkEmail(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule, email string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return l.check(w, r, rule, hex.EncodeToString(sum[:16]))
}

// general limits every address. Unlike check, it lets requests through while
// Redis is down, so that public market data stays available.
func (l limits) general(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, wait, err := l.limiter.Allow(r.Context(), limitGeneral, clientIP(r, l.trusted))
		if err == nil && !ok {
			refuse(w, r, wait)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func refuse(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	writeError(w, r, http.StatusTooManyRequests, "too_many_requests", "Too many requests. Wait a moment and try again.")
}

// clientIP finds the visitor's address. Anyone can send an X-Forwarded-For
// header, so it counts only when the request comes from our own proxy. Each
// proxy adds the address it saw at the end, so we read from the right and stop
// at the first address that isn't ours.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := remote.Addr().Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isTrusted(ip, trusted); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = hop.Unmap()
	}
	if ip.Is6() {
		network, _ := ip.Prefix(64)
		return network.Addr().String()
	}
	return ip.String()
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
