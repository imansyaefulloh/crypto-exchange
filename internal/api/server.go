// Package api is the public entry point of the exchange. It accepts HTTP
// requests, but never decides balances or trades itself.
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// readyTimeout limits how long a readiness check waits for the database.
const readyTimeout = 2 * time.Second

// NewHandler returns the routes served by the API. pingDB reports whether the
// database answers. It is a function rather than a database pool, because that
// is all this package needs and it keeps the tests simple.
func NewHandler(pingDB func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(pingDB))
	return mux
}

// handleHealthz reports only that this process can answer requests. It does
// not check other systems, because restarting the API can't repair them.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeStatus(w, http.StatusOK, "ok")
}

// handleReadyz reports whether the API can do useful work right now, which
// also needs the database.
func handleReadyz(pingDB func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := pingDB(ctx); err != nil {
			slog.WarnContext(ctx, "database not ready", "error", err)
			writeStatus(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		writeStatus(w, http.StatusOK, "ok")
	}
}

func writeStatus(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	// A write error means the client has gone away, so nobody is left to tell.
	_, _ = fmt.Fprintf(w, "{\"status\":%q}\n", status)
}
