// Package api is the public entry point of the exchange. It accepts HTTP
// requests, but never decides balances or trades itself.
package api

import (
	"context"
	"log/slog"
	"net/http"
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
}

// NewHandler returns all the routes served by the API.
func NewHandler(d Deps) http.Handler {
	r := newRouter(d)
	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(d.Log, d.PingDB))

	auth := authHandlers{log: d.Log, identity: d.Identity}
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", auth.register)
		r.Post("/auth/email/verify", auth.verifyEmail)
		r.Post("/auth/email/resend", auth.resendVerification)
	})
	return r
}

// newRouter returns a router with the parts every request passes through.
func newRouter(d Deps) *chi.Mux {
	r := chi.NewRouter()
	r.Use(traced(d.Tracer), recordRequests(d.Log, d.Metrics), recoverPanics(d.Log))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "not_found", "There is nothing at this address.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "This address doesn't accept that method.")
	})
	return r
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
