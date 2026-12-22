package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/ledger"
)

const (
	checkEvery  = time.Minute
	verifyEvery = time.Hour
)

// Reconciler proves that the engine and the ledger agree. They calculate the
// same balances in different ways, so a bug in one of them shows up here.
type Reconciler struct {
	db         *pgxpool.Pool
	engine     exchangev1.EngineQueryServiceClient
	log        *slog.Logger
	mismatches prometheus.Counter
	// These two are vectors without labels, because a vector has no value until
	// the first check. A plain gauge would start at a misleading zero.
	lastRun   *prometheus.GaugeVec
	insurance *prometheus.GaugeVec
	// patience is how long the ledger may be behind the engine.
	patience time.Duration
}

// NewReconciler returns a reconciler. It only reads.
func NewReconciler(pool *pgxpool.Pool, engine exchangev1.EngineQueryServiceClient, log *slog.Logger, reg prometheus.Registerer) *Reconciler {
	r := &Reconciler{
		db: pool, engine: engine, log: log, patience: 20 * time.Second,
		mismatches: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ledger_mismatches_total", Help: "Differences found between the engine and the ledger.",
		}),
		lastRun: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "ledger_last_check_timestamp_seconds", Help: "When the last complete check finished.",
		}, nil),
		insurance: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "insurance_fund_usdt", Help: "Money in the insurance fund. It can be negative.",
		}, nil),
	}
	reg.MustRegister(r.mismatches, r.lastRun, r.insurance)
	return r
}

// Run checks every minute until ctx is cancelled.
func (r *Reconciler) Run(ctx context.Context) error {
	check, verify := time.NewTicker(checkEvery), time.NewTicker(verifyEvery)
	defer check.Stop()
	defer verify.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return nil
		case <-check.C:
			err = r.Check(ctx)
		case <-verify.C:
			err = r.verify(ctx)
		}
		if err != nil && ctx.Err() == nil {
			r.log.WarnContext(ctx, "couldn't check the ledger", "error", err)
		}
	}
}

// Check compares all balances once.
func (r *Reconciler) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, r.patience)
	defer cancel()
	want, err := r.engine.GetBalances(ctx, &exchangev1.GetBalancesRequest{})
	if err != nil {
		return fmt.Errorf("ask engine: %w", err)
	}
	if err := r.waitFor(ctx, want.GetCommandOffset()); err != nil {
		return err
	}
	problems, err := ledger.Compare(ctx, r.db, want)
	if err != nil {
		return err
	}
	r.report(ctx, problems)
	for _, b := range want.GetBalances() {
		if b.GetAccount() == "house:insurance" {
			r.insurance.WithLabelValues().Set(float64(b.GetAmount()) / fixed.USDTScale)
		}
	}
	r.lastRun.WithLabelValues().SetToCurrentTime()
	return nil
}

func (r *Reconciler) verify(ctx context.Context) error {
	problems, err := ledger.Verify(ctx, r.db)
	r.report(ctx, problems)
	return err
}

func (r *Reconciler) report(ctx context.Context, problems []string) {
	for _, p := range problems {
		r.mismatches.Inc()
		r.log.ErrorContext(ctx, "ledger mismatch", "difference", p)
	}
}

// waitFor waits until the ledger contains a command. The engine is always a
// little ahead.
func (r *Reconciler) waitFor(ctx context.Context, commandOffset int64) error {
	for {
		saved, err := db.New(r.db).SavedCommand(ctx, consumerName)
		if err != nil {
			return fmt.Errorf("read progress: %w", err)
		}
		if saved >= commandOffset {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the ledger is at command %d and the engine at %d", saved, commandOffset)
		case <-time.After(20 * time.Millisecond):
		}
	}
}
