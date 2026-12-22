//go:build integration

package worker

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

type fakeEngine struct {
	exchangev1.EngineQueryServiceClient
	offset   int64
	balances []*exchangev1.LedgerEntry
}

func (f fakeEngine) GetBalances(context.Context, *exchangev1.GetBalancesRequest, ...grpc.CallOption) (*exchangev1.GetBalancesResponse, error) {
	return &exchangev1.GetBalancesResponse{CommandOffset: f.offset, Balances: f.balances}, nil
}

func TestReconcile_ReportsOnlyRealDifferences(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	user, id := depositRow(t, pool)
	e := engine.New(markets.Default())
	first := e.Apply(depositCommand(user, id, 500), 0, 1000)
	saver := newSaver(pool, "", platform.Topics{})
	var log bytes.Buffer
	check := func(f fakeEngine) *Reconciler {
		return NewReconciler(pool, f, slog.New(slog.NewTextHandler(&log, nil)), prometheus.NewRegistry())
	}

	// The worker is behind the engine: the check waits for it.
	go func() {
		time.Sleep(100 * time.Millisecond)
		if err := saver.save(context.Background(), []*kgo.Record{eventRecord(t, 0, first)}); err != nil {
			t.Error(err)
		}
	}()
	r := check(fakeEngine{offset: 0, balances: e.Balances()})
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := testutil.ToFloat64(r.mismatches); n != 0 {
		t.Errorf("%v differences reported for equal balances: %s", n, log.String())
	}

	// The worker is far behind. That is a delay, not wrong money.
	r = check(fakeEngine{offset: 50, balances: nil})
	r.patience = 300 * time.Millisecond
	if err := r.Check(t.Context()); err == nil || testutil.ToFloat64(r.mismatches) != 0 {
		t.Errorf("error = %v, differences %v; want an error and no difference", err, testutil.ToFloat64(r.mismatches))
	}

	wrong := e.Balances()
	wrong[0].Amount++
	r = check(fakeEngine{offset: 0, balances: wrong})
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := testutil.ToFloat64(r.mismatches); n != 1 || !strings.Contains(log.String(), "house:faucet") {
		t.Errorf("%v differences, log %q; want one for house:faucet", n, log.String())
	}
}

func TestVerify_FindsABalanceThatItsEntriesDontExplain(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	user, id := depositRow(t, pool)
	events := engine.New(markets.Default()).Apply(depositCommand(user, id, 500), 0, 1000)
	if err := newSaver(pool, "", platform.Topics{}).save(t.Context(), []*kgo.Record{eventRecord(t, 0, events)}); err != nil {
		t.Fatal(err)
	}
	r := NewReconciler(pool, nil, slog.New(slog.DiscardHandler), prometheus.NewRegistry())

	if err := r.verify(t.Context()); err != nil || testutil.ToFloat64(r.mismatches) != 0 {
		t.Fatalf("error %v, %v differences in a correct ledger", err, testutil.ToFloat64(r.mismatches))
	}
	if _, err := pool.Exec(t.Context(), `UPDATE ledger_accounts SET balance = balance + 1 WHERE name = 'house:faucet'`); err != nil {
		t.Fatal(err)
	}
	if err := r.verify(t.Context()); err != nil || testutil.ToFloat64(r.mismatches) != 1 {
		t.Errorf("error %v, %v differences; want 1", err, testutil.ToFloat64(r.mismatches))
	}
}
