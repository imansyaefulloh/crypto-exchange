// Package api is the public entry point of the exchange. It accepts HTTP
// requests, but never decides balances or trades itself.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"
)

// readyTimeout limits how long a readiness check waits for the database.
const readyTimeout = 2 * time.Second

// Deps are the things the API needs from outside. main supplies the real ones
// and tests supply simple replacements.
type Deps struct {
	Log     *slog.Logger
	Metrics prometheus.Registerer
	Tracer  trace.TracerProvider
	// PingDB returns an error when the database doesn't answer.
	PingDB   func(context.Context) error
	Identity identityService
	Accounts accountsService
	Trading  tradingService
	Candles  candleService
	Admin    adminService
	// PublicURL is the address of the website, such as https://example.com.
	PublicURL string
	Limiter   limiter
	// TrustedProxies may tell us a visitor's address.
	TrustedProxies []netip.Prefix
	// Live serves WebSocket connections at /ws.
	Live http.Handler
	// SessionsChanged is called when a session may have ended.
	SessionsChanged func(context.Context)
}

// NewHandler returns all the routes served by the API.
func NewHandler(d Deps) http.Handler {
	mux := http.NewServeMux()
	r := newRouter(d)
	mux.Handle("/", r)
	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(d.Log, d.PingDB))

	limits := limits{limiter: d.Limiter, trusted: d.TrustedProxies, log: d.Log}
	auth := authHandlers{log: d.Log, identity: d.Identity, limits: limits, sessionsChanged: d.SessionsChanged}
	account := accountHandlers{log: d.Log, accounts: d.Accounts, trading: d.Trading}
	orders := tradingHandlers{log: d.Log, trading: d.Trading, limits: limits}
	candles := candleHandlers{tradingHandlers: orders, service: d.Candles}
	admins := adminHandlers{log: d.Log, admin: d.Admin}
	// A connection can last for hours. Without the usual logs and measurements,
	// it doesn't look like a very slow request.
	mux.Handle("GET /ws", limits.general(d.Live))
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(refuseOtherSites(d.PublicURL), limits.general)
		r.Post("/auth/register", auth.register)
		r.Post("/auth/login", auth.login)
		r.Post("/auth/logout", auth.logout)
		r.Post("/auth/email/verify", auth.verifyEmail)
		r.Post("/auth/email/resend", auth.resendVerification)
		r.Post("/auth/password/forgot", auth.forgotPassword)
		r.Post("/auth/password/reset", auth.resetPassword)

		r.Get("/markets", orders.markets)
		r.Get("/markets/{symbol}/book", orders.book)
		r.Get("/markets/{symbol}/funding", orders.fundingRates)
		r.Get("/markets/{symbol}/trades", candles.trades)
		r.Get("/markets/{symbol}/candles", candles.candles)

		r.Group(func(r chi.Router) {
			r.Use(requireUser(d.Log, d.Identity))
			r.Get("/me", auth.me)
			r.Get("/account", account.balance)
			r.Get("/ledger", account.ledger)
			r.Get("/deposits", account.deposits)
			r.Get("/orders", orders.list)
			r.Get("/fills", orders.fills)
			r.Get("/liquidations", orders.liquidations)
			r.Get("/triggers", orders.triggers)
			r.Get("/funding", orders.funding)
			r.Put("/positions/{symbol}/triggers", orders.setTriggers)
			r.Delete("/positions/{symbol}/triggers", orders.removeTriggers)
			r.Delete("/orders", orders.cancelAll)
			r.Delete("/orders/{id}", orders.cancel)
			r.Put("/markets/{symbol}/leverage", orders.setLeverage)
			r.With(requireVerified).Post("/deposits", account.deposit)
			r.With(requireVerified).Post("/orders", orders.place)
			r.Get("/scenarios", admins.running)
			r.With(requireVerified).Post("/scenarios", admins.startScenario)
			r.With(requireAdmin).Get("/admin/status", admins.status)
		})
	})
	return mux
}

// newRouter returns a router with the parts every request passes through.
func newRouter(d Deps) *chi.Mux {
	r := chi.NewRouter()
	r.Use(protectResponses, traced(d.Tracer), recordRequests(d.Log, d.Metrics), recoverPanics(d.Log))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "not_found", "There is nothing at this address.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "This address doesn't accept that method.")
	})
	return r
}

// refuseOtherSites stops other websites from making changes with a visitor's
// cookies. Browsers say where a request comes from, and pages can't fake that.
func refuseOtherSites(publicURL string) func(http.Handler) http.Handler {
	check := http.NewCrossOriginProtection()
	if err := check.AddTrustedOrigin(publicURL); err != nil {
		panic(err) // main has already checked this setting.
	}
	check.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusForbidden, "wrong_origin", "This request came from another website.")
	}))
	return check.Handler
}

// handleHealthz reports only that this process can answer requests. It does
// not check other systems, because restarting the API can't repair them.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusBody{"ok"})
}

// handleReadyz reports whether the API can do useful work right now, which
// also needs the database.
func handleReadyz(log *slog.Logger, pingDB func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := pingDB(ctx); err != nil {
			log.WarnContext(ctx, "database not ready", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, statusBody{"unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, statusBody{"ok"})
	}
}

type statusBody struct {
	Status string `json:"status"`
}
