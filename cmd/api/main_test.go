package main

import (
	"log/slog"
	"strings"
	"testing"

	"crypto-exchange/internal/platform"
)

func TestRun_ListsEveryMissingSetting(t *testing.T) {
	t.Parallel()
	nothing := func(string) string { return "" }

	err := platform.RunService(t.Context(), "api", nothing, slog.New(slog.DiscardHandler), run)

	for _, key := range []string{"HTTP_ADDR", "METRICS_ADDR", "DATABASE_URL", "REDIS_ADDR", "PUBLIC_URL"} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("error = %v, want it to name %s", err, key)
		}
	}
}
