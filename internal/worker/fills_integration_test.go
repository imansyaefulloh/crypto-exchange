//go:build integration

package worker

import (
	"math"
	"slices"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
	"crypto-exchange/internal/trading"
)

// exchange is a real engine whose events go straight into the database.
type exchange struct {
	now    int64 // in milliseconds
	t      *testing.T
	pool   *pgxpool.Pool
	saver  *EventSaver
	engine *engine.Engine
	offset int64
}

func newExchange(t *testing.T) *exchange {
	t.Helper()
	pool := testkit.Postgres(t)
	return &exchange{t: t, pool: pool, saver: newSaver(pool, "", platform.Topics{}), engine: engine.New(markets.Default()), now: 1000}
}

func (x *exchange) apply(cmd *exchangev1.Command) {
	x.t.Helper()
	events := x.engine.Apply(cmd, x.offset, x.now)
	if err := x.saver.save(x.t.Context(), []*kgo.Record{eventRecord(x.t, x.offset, events)}); err != nil {
		x.t.Fatal(err)
	}
	x.offset++
}

func (x *exchange) trader(amount int64) uuid.UUID {
	x.t.Helper()
	user, id := depositRow(x.t, x.pool)
	x.apply(depositCommand(user, id, amount))
	return user
}

func (x *exchange) limit(user uuid.UUID, side exchangev1.Side, price, qty int64) {
	x.t.Helper()
	x.apply(&exchangev1.Command{UserId: user.String(), Action: &exchangev1.Command_PlaceOrder{PlaceOrder: &exchangev1.PlaceOrder{
		OrderId: uuid.NewV7().String(), Symbol: "BTCUSDT-PERP", Side: side, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Price: price, Qty: qty,
	}}})
}

// checkLedger compares the engine with the ledger, like the reconciler does.
func (x *exchange) checkLedger(when string) {
	x.t.Helper()
	problems, err := ledger.Compare(x.t.Context(), x.pool, runner.Balances(x.engine))
	if err != nil {
		x.t.Fatal(err)
	}
	if len(problems) > 0 {
		x.t.Errorf("after %s, the ledger is wrong: %q", when, problems)
	}
}

func TestSave_FillsAndMoneyMatchTheEngine(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	ana, ben := x.trader(10_000_000_000), x.trader(10_000_000_000)

	x.limit(ben, sell, 600_000, 100)
	x.limit(ana, buy, 600_000, 100)
	x.checkLedger("opening")
	x.limit(ben, buy, 601_003, 33)
	x.limit(ana, sell, 601_003, 33)
	x.checkLedger("reducing")
	x.limit(ana, buy, 599_001, 200)
	x.limit(ben, sell, 599_001, 150)
	x.limit(ben, buy, 599_999, 300)
	x.limit(ana, sell, 599_999, 300)
	x.checkLedger("flipping")

	fills, err := trading.New(x.pool, nil, nil, nil).Fills(t.Context(), ana, "", math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 4 {
		t.Fatalf("ana has %d fills, want 4", len(fills))
	}
	if !slices.IsSortedFunc(fills, func(a, b db.Fill) int { return int(b.ID - a.ID) }) {
		t.Error("the newest fill isn't first")
	}
	// Ana bought 0.1 BTC for 6,000 as the taker, and later sold 0.033 of it.
	first, second := fills[3], fills[2]
	if first.UserID != ana || first.Side != "buy" || first.Role != "taker" || first.Fee != 3_000_000 || first.RealizedPnl != 0 {
		t.Errorf("first fill = %+v", first)
	}
	if second.Side != "sell" || second.Qty != 33 || second.RealizedPnl != 1003*33*100 {
		t.Errorf("second fill = %+v", second)
	}
	if maker := fills[1]; maker.Role != "maker" || maker.Side != "buy" {
		t.Errorf("third fill = %+v, want ana as the maker", maker)
	}
	older, err := trading.New(x.pool, nil, nil, nil).Fills(t.Context(), ana, "BTCUSDT-PERP", second.ID)
	if err != nil || len(older) != 1 || older[0].ID != first.ID {
		t.Errorf("next page = %+v, %v", older, err)
	}
	if none, _ := trading.New(x.pool, nil, nil, nil).Fills(t.Context(), ana, "ETHUSDT-PERP", math.MaxInt64); len(none) != 0 {
		t.Errorf("the other market has %d fills", len(none))
	}
}
