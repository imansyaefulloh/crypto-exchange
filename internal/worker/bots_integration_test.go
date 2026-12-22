//go:build integration

package worker

import (
	"testing"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/simulator"
	"crypto-exchange/internal/trading"
)

func TestSave_BotOrdersOnlyWithAFill(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	maker := simulator.MakerID
	x.apply(depositCommand(maker, uuid.New(), 10_000_000_000))
	ana := x.trader(10_000_000_000)
	quotes := func(price int64) {
		x.apply(&exchangev1.Command{UserId: maker.String(), Action: &exchangev1.Command_ReplaceQuotes{ReplaceQuotes: &exchangev1.ReplaceQuotes{
			Symbol: btc, Quotes: []*exchangev1.Quote{
				{OrderId: uuid.NewV7().String(), Side: buy, Price: price - 100, Qty: 50}, {OrderId: uuid.NewV7().String(), Side: sell, Price: price + 100, Qty: 50},
			},
		}}})
	}
	quotes(600_000)
	quotes(600_500)
	x.limit(ana, buy, 600_600, 20) // Meets the second set of quotes.
	quotes(600_700)

	service := trading.New(x.pool, nil, nil, nil)
	orders, err := service.Orders(t.Context(), maker, trading.OrderFilter{Before: uuid.Max()})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 1 || orders[0].Filled != 20 || orders[0].Status != "cancelled" || orders[0].Reason != "replaced" {
		t.Errorf("saved %+v, want only the order with a fill, in its last state", orders)
	}
	x.checkLedger("trading with a bot")

	for user, want := range map[uuid.UUID]error{simulator.MakerID: nil, simulator.NoiseID: nil, ana: trading.ErrNotABot, uuid.New(): trading.ErrNotABot} {
		if got := service.CheckBot(t.Context(), user); got != want { //nolint:errorlint // returned as it is
			t.Errorf("CheckBot(%s) = %v, want %v", user, got, want)
		}
	}
}
