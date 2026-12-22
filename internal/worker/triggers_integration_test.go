//go:build integration

package worker

import (
	"fmt"
	"slices"
	"testing"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

func TestSave_TriggersKeepTheirHistory(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	ana, other := x.trader(10_000_000_000), x.trader(10_000_000_000)
	x.limit(other, sell, 600_000, 100)
	x.apply(&exchangev1.Command{UserId: ana.String(), Action: &exchangev1.Command_PlaceOrder{PlaceOrder: &exchangev1.PlaceOrder{
		OrderId: uuid.NewV7().String(), Symbol: btc, Side: buy, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Price: 600_000, Qty: 100,
		TakeProfit: 610_000, StopLoss: 580_000,
	}}})
	x.apply(&exchangev1.Command{UserId: ana.String(), Action: &exchangev1.Command_SetTriggers{SetTriggers: &exchangev1.SetTriggers{
		Symbol: btc, TakeProfit: 610_000, StopLoss: 590_000,
	}}})
	x.limit(other, buy, 595_000, 100)
	x.tick(590_000)
	x.checkLedger("a stop-loss")

	service := trading.New(x.pool, nil, nil, nil)
	rows, err := service.Triggers(t.Context(), ana, btc, uuid.Max())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprint(r.Kind, " ", r.Price, " ", r.Status, " ", r.Reason))
	}
	want := []string{"stop_loss 590000 triggered ", "stop_loss 580000 cancelled replaced", "take_profit 610000 cancelled other_triggered"}
	if !slices.Equal(got, want) {
		t.Errorf("triggers = %q\nwant %q", got, want)
	}
	orders, err := service.Orders(t.Context(), ana, trading.OrderFilter{Before: uuid.Max()})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 || !slices.ContainsFunc(orders, func(o db.Order) bool { return o.TakeProfit == 610_000 && o.StopLoss == 580_000 }) ||
		!slices.ContainsFunc(orders, func(o db.Order) bool { return o.Reason == "stop_loss" && o.Status == "filled" }) {
		t.Errorf("orders = %+v", orders)
	}
}
