package platform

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

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"golang.org/x/sync/errgroup"
)

const shutdownTimeout = 10 * time.Second

// Service is what every program in this project starts with.
type Service struct {
	Settings *Settings
	Log      *slog.Logger
	Metrics  *prometheus.Registry
	Tracer   *sdktrace.TracerProvider
	// Group runs the parts of the service. If one part fails, the context
	// given to run is cancelled and the others stop too.
	Group *errgroup.Group
}

// Main runs a service until it fails or the system asks it to stop. The run
// function starts the parts of the service in Service.Group and returns;
// cleanup functions it returns are called after all parts have stopped.
func Main(name string, run func(context.Context, *Service) (cleanup func(), err error)) {
	log := NewLogger(os.Stderr, name)
	slog.SetDefault(log)

	// Ctrl+C sends SIGINT. Docker sends SIGTERM when it stops a container.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, go back to normal handling, so that a second
	// Ctrl+C ends the program at once.
	context.AfterFunc(ctx, stop)

	if err := RunService(ctx, name, os.Getenv, log, run); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
	log.Info("stopped cleanly")
}

// RunService is Main without the parts that belong to the operating system,
// so tests can call it.
func RunService(ctx context.Context, name string, getenv func(string) string, log *slog.Logger,
	run func(context.Context, *Service) (func(), error),
) (err error) {
	settings := NewSettings(getenv)
	metricsAddr := settings.Addr("METRICS_ADDR")

	exporter, err := NewTraceExporter(ctx, settings.Optional("TRACE_URL"))
	if err != nil {
		return err
	}
	tracer := NewTracer(name, exporter, settings.OptionalInt("TRACE_PERCENT", 100))
	// Libraries find these through OpenTelemetry's global settings.
	otel.SetTracerProvider(tracer)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		err = errors.Join(err, tracer.Shutdown(flushCtx))
	}()

	group, ctx := errgroup.WithContext(ctx)
	s := &Service{Settings: settings, Log: log, Metrics: NewMetrics(), Tracer: tracer, Group: group}
	cleanup, err := run(ctx, s)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return err
	}
	s.ServeHTTP(ctx, metricsAddr, MetricsHandler(s.Metrics))
	return group.Wait()
}

// ServeHTTP adds an HTTP server to the service.
func (s *Service) ServeHTTP(ctx context.Context, addr string, h http.Handler) {
	s.Group.Go(func() error {
		var lc net.ListenConfig
		ln, err := lc.Listen(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("open port: %w", err)
		}
		s.Log.InfoContext(ctx, "listening", "addr", ln.Addr().String())
		return Serve(ctx, ln, h, shutdownTimeout)
	})
}
