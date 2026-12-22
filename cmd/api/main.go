// Command api runs the exchange's public HTTP server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"crypto-exchange/internal/api"
	"crypto-exchange/internal/platform"
)

const shutdownTimeout = 10 * time.Second

func main() {
	// Ctrl+C sends SIGINT. Docker sends SIGTERM when it stops a container.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, go back to normal handling, so that a second
	// Ctrl+C ends the program at once.
	context.AfterFunc(ctx, stop)

	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

// run holds everything main would do. Unlike main, it returns errors and takes
// its inputs as parameters, so tests can call it.
func run(ctx context.Context, getenv func(string) string) error {
	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	db, err := platform.OpenPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("open port: %w", err)
	}

	slog.Info("api listening", "addr", ln.Addr().String())
	if err := platform.Serve(ctx, ln, api.NewHandler(db.Ping), shutdownTimeout); err != nil {
		return err
	}
	slog.Info("api stopped cleanly")
	return nil
}
