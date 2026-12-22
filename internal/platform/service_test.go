package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
)

func runTestService(ctx context.Context, metricsAddr string, run func(context.Context, *Service) (func(), error)) error {
	getenv := func(key string) string { return map[string]string{"METRICS_ADDR": metricsAddr}[key] }
	return RunService(ctx, "test", getenv, slog.New(slog.DiscardHandler), run)
}

func TestRunService_ReportsAPortInUse(t *testing.T) {
	t.Parallel()
	addr := listen(t).Addr().String()

	err := runTestService(t.Context(), addr, func(context.Context, *Service) (func(), error) { return nil, nil })

	if err == nil || !strings.Contains(err.Error(), addr) {
		t.Errorf("error = %v, want it to name %s", err, addr)
	}
}

func TestRunService_StopsEveryPartWhenOneFails(t *testing.T) {
	t.Parallel()
	broken := errors.New("broken part")
	var otherStopped, cleaned bool

	err := runTestService(t.Context(), freeAddr(t), func(ctx context.Context, s *Service) (func(), error) {
		s.ServeHTTP(ctx, freeAddr(t), http.NotFoundHandler())
		s.Group.Go(func() error { return broken })
		s.Group.Go(func() error { <-ctx.Done(); otherStopped = true; return nil })
		return func() { cleaned = otherStopped }, nil
	})

	if !errors.Is(err, broken) {
		t.Errorf("error = %v, want the first failure", err)
	}
	if !cleaned {
		t.Error("cleanup didn't run after the other part had stopped")
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}
