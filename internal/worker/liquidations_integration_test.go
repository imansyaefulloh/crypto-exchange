//go:build integration

package worker

import (
	"log/slog"
	"testing"
	"uuid"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

func (x *exchange) tick(price int64) {
	x.t.Helper()
	x.apply(&exchangev1.Command{Action: &exchangev1.Command_IndexTick{IndexTick: &exchangev1.IndexTick{
		Prices: []*exchangev1.IndexPrice{{Symbol: btc, Price: price}},
	}}})
}

// crash lets a long position of 0.1 BTC with 10x leverage fall to 54,271.3. The
// buyers wait at the given prices with 0.05 BTC each.
func (x *exchange) crash(buyers ...int64) uuid.UUID {
	x.t.Helper()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	long, other := x.trader(10_000_000_000), x.trader(10_000_000_000)
	x.limit(other, sell, 600_000, 100)
	x.limit(long, buy, 600_000, 100)
	x.tick(545_000)
	for _, price := range buyers {
		x.limit(other, buy, price, 50)
		x.tick(542_713)
	}
	return long
}

func TestSave_LiquidationMatchesTheLedger(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		buyers                      []int64
		pnl, insured, fee, returned int64
	}{
		"margin left, in two steps": {[]int64{546_000, 545_000}, -545_000_000, 0, 27_275_000, 27_725_000},
		"shortfall, in two steps":   {[]int64{540_000, 538_000}, -610_000_000, 10_000_000, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			x := newExchange(t)
			long := x.crash(tt.buyers...)
			x.checkLedger(name)

			saved, err := trading.New(x.pool, nil, nil, nil).Liquidations(t.Context(), long, "", uuid.Max())
			if err != nil {
				t.Fatal(err)
			}
			if len(saved) != 1 {
				t.Fatalf("%d records, want one: %+v", len(saved), saved)
			}
			l := saved[0]
			if !l.Finished || l.Size != 100 || l.ClosedQty != 100 || l.MarkPrice != 542_713 || l.Margin != 600_000_000 ||
				l.RealizedPnl != tt.pnl || l.Insured != tt.insured || l.Fee != tt.fee || l.Returned != tt.returned {
				t.Errorf("saved %+v", l)
			}
			// The closing order is in the history too, and its fills cost no fee.
			var filled, fees int64
			if err := x.pool.QueryRow(t.Context(), `SELECT o.filled, sum(f.fee)::bigint FROM orders o JOIN fills f ON f.order_id = o.id
				WHERE o.id = $1 AND o.reason = 'liquidation' AND o.status = 'filled' GROUP BY o.id`, l.ID).Scan(&filled, &fees); err != nil {
				t.Fatal(err)
			}
			if filled != 100 || fees != 0 {
				t.Errorf("the order filled %d lots with fees of %d", filled, fees)
			}
		})
	}
}

// A large loss can empty the insurance fund. The books must still be right.
func TestSave_NegativeInsuranceFund(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	long, other := x.trader(5_000_000_000_000), x.trader(50_000_000_000_000) // 5 and 50 million USDT
	for range 40 {
		x.limit(other, sell, 600_000, 10_000)
		x.limit(long, buy, 600_000, 10_000)
	}
	x.tick(300_000) // Half of 24 million is lost, but the margin was only 2.4 million.
	for range 40 {
		x.limit(other, buy, 300_000, 10_000)
	}
	x.tick(300_000)
	x.checkLedger("a huge loss")

	r := NewReconciler(x.pool, fakeEngine{offset: x.engine.Offset(), balances: x.engine.Balances()}, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := testutil.ToFloat64(r.insurance); got != 1_000_000-9_600_000 {
		t.Errorf("the fund has %f USDT, want -8.6 million", got)
	}
}
