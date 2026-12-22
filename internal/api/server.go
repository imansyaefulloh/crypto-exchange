// Package api is the public entry point of the exchange. It accepts HTTP
// requests, but never decides balances or trades itself.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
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

// Serve handles requests on ln until ctx is cancelled. It then refuses new
// connections and gives active requests up to shutdownTimeout to finish.
//
// It returns nil after a clean stop.
func Serve(ctx context.Context, ln net.Listener, h http.Handler, shutdownTimeout time.Duration) error {
	srv := &http.Server{
		Handler: h,
		// Without these limits, a client could hold connections open forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// The buffer lets this goroutine finish even if nobody reads the result.
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}

	// ctx is already cancelled, so a normal child context would also be
	// cancelled and give active requests no time at all.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(stopCtx); err != nil {
		return fmt.Errorf("shut down http: %w", errors.Join(err, srv.Close()))
	}
	return nil
}
