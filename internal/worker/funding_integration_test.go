//go:build integration

package worker

import (
	"math"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

func TestSave_FundingMatchesTheLedger(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	ana, ben, cat := x.trader(10_000_000_000), x.trader(10_000_000_000), x.trader(10_000_000_000)
	x.limit(ana, sell, 600_000, 3)
	x.limit(ben, buy, 600_000, 1)
	x.limit(cat, buy, 600_000, 2)
	x.tick(600_001)
	for x.now = 8 * 3600 * 1000; x.now <= 16*3600*1000; x.now += 8 * 3600 * 1000 {
		x.tick(600_001) // Both payments of ben and cat are rounded up.
		x.checkLedger("funding")
	}

	service := trading.New(x.pool, nil, nil, nil)
	for _, tt := range []struct {
		user   string
		amount int64
	}{{ana.String(), 18_000}, {ben.String(), -6_001}, {cat.String(), -12_001}} {
		var margin int64
		if err := x.pool.QueryRow(t.Context(), `SELECT sum(e.amount)::bigint FROM ledger_entries e JOIN ledger_transactions t ON t.id = e.transaction_id
			JOIN ledger_accounts a ON a.id = e.account_id WHERE t.reason = 'funding' AND a.name = $1`, "user:"+tt.user+":margin:"+btc).Scan(&margin); err != nil {
			t.Fatal(err)
		}
		if margin != 2*tt.amount {
			t.Errorf("the ledger moved %d, want %d", margin, 2*tt.amount)
		}
	}
	rows, err := service.FundingPayments(t.Context(), ben, btc, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Amount != -6_001 || rows[0].Size != 1 || rows[0].Rate != 100 || rows[0].MarkPrice != 600_001 || !rows[0].CreatedAt.After(rows[1].CreatedAt) {
		t.Errorf("payments = %+v", rows)
	}
	older, err := service.FundingPayments(t.Context(), ben, "", rows[0].ID)
	if err != nil || len(older) != 1 || older[0].ID != rows[1].ID {
		t.Errorf("older payments = %+v (%v)", older, err)
	}
}
