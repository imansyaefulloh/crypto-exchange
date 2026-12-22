// Command api runs the exchange's public HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"crypto-exchange/internal/api"
	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/platform"
)

const shutdownTimeout = 10 * time.Second

func main() {
	slog.SetDefault(platform.NewLogger(os.Stderr, "api"))

	// Ctrl+C sends SIGINT. Docker sends SIGTERM when it stops a container.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, go back to normal handling, so that a second
	// Ctrl+C ends the program at once.
	context.AfterFunc(ctx, stop)

	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
	slog.Info("api stopped cleanly")
}

// run holds everything main would do. Unlike main, it returns errors and takes
// its inputs as parameters, so tests can call it.
func run(ctx context.Context, getenv func(string) string) (err error) {
	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	tracer, err := platform.NewTracer(ctx, "api", cfg.TraceURL)
	if err != nil {
		return err
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		err = errors.Join(err, tracer.Shutdown(flushCtx))
	}()

	db, err := platform.OpenPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	metrics := platform.NewMetrics()
	handler := api.NewHandler(api.Deps{
		Log: slog.Default(), Metrics: metrics, Tracer: tracer, PingDB: db.Ping,
		Identity: identity.New(db),
	})

	// If one server fails, the group cancels ctx and the other stops too.
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return listenAndServe(ctx, cfg.HTTPAddr, handler) })
	g.Go(func() error { return listenAndServe(ctx, cfg.MetricsAddr, platform.MetricsHandler(metrics)) })
	return g.Wait()
}

func listenAndServe(ctx context.Context, addr string, h http.Handler) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("open port: %w", err)
	}
	slog.Info("listening", "addr", ln.Addr().String())
	return platform.Serve(ctx, ln, h, shutdownTimeout)
}
