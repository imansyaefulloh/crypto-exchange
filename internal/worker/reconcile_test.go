package worker

import (
	"log/slog"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestReconcile_ReportsNothingBeforeTheFirstCheck(t *testing.T) {
	t.Parallel()
	reg := prometheus.NewRegistry()
	NewReconciler(nil, nil, slog.New(slog.DiscardHandler), reg)

	// A zero would look like an empty insurance fund after every restart.
	for _, name := range []string{"insurance_fund_usdt", "ledger_last_check_timestamp_seconds"} {
		if n, err := testutil.GatherAndCount(reg, name); err != nil || n != 0 {
			t.Errorf("%s has %d values, %v; want none", name, n, err)
		}
	}
}
