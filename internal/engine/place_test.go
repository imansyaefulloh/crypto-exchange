package engine

import (
	"fmt"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	buy  = exchangev1.Side_SIDE_BUY
	sell = exchangev1.Side_SIDE_SELL
)

func limit(user, id, symbol string, side exchangev1.Side, price, qty int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_PlaceOrder{PlaceOrder: &exchangev1.PlaceOrder{
		OrderId: id, Symbol: symbol, Side: side, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Price: price, Qty: qty,
	}}}
}

// lastOrder returns the last change of one order, such as "OPEN" or
// "REJECTED price_band".
func lastOrder(events []*exchangev1.Event, id string) string {
	got := ""
	for _, ev := range events {
		if o := ev.GetOrderChanged(); o.GetOrderId() == id {
			got = o.GetStatus().String()[len("ORDER_STATUS_"):]
			if o.GetReason() != "" {
				got += " " + o.GetReason()
			}
		}
	}
	return got
}

func (h *harness) want(events []*exchangev1.Event, id, want string) {
	h.t.Helper()
	if got := lastOrder(events, id); got != want {
		h.t.Errorf("order %s is %q, want %q", id, got, want)
	}
}

func (h *harness) wantMoney(user string, available, inOrders fixed.USDT) {
	h.t.Helper()
	if got := h.e.Account(user); got.Available != available || got.InOrders != inOrders {
		h.t.Errorf("%s has %s and %s in orders, want %s and %s", user, got.Available, got.InOrders, available, inOrders)
	}
}

func TestPlace_ReservesMarginAndFee(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	h.apply(deposit("ben", "d2", 1000*usdt))

	// 0.1 BTC at 59,000 is 5,900 USDT: 590 margin at 10x, and a 2.95 fee.
	h.want(h.apply(limit("ana", "o1", btc, buy, 590_000, 100)), "o1", "OPEN")
	h.wantMoney("ana", 407_050_000, 592_950_000)

	// A sell could fill at the best bid, which is higher than its limit. It
	// needs margin for that price. (Matching comes with the next slice.)
	h.want(h.apply(limit("ben", "o2", btc, sell, 594_000, 100)), "o2", "OPEN")
	h.wantMoney("ben", 1000*usdt-596_970_000, 596_970_000)
}

func TestPlace_RoundsTheReserveUp(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	// 3,000.01 at 10x: the margin is 300.001 and the fee 1.500005 USDT.
	h.apply(limit("ana", "o", eth, buy, 300_001, 100))
	h.wantMoney("ana", 1000*usdt-301_501_005, 301_501_005)
	// 0.01 of it: margin 3.00001 and fee 0.01500005, which rounds up.
	h.apply(limit("ana", "p", eth, buy, 300_001, 1))
	h.wantMoney("ana", 1000*usdt-301_501_005-3_015_011, 301_501_005+3_015_011)
}

func TestPlace_Rules(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		cmd  *exchangev1.Command
		want string
	}{
		{"unknown market", limit("ana", "o", "DOGE", buy, 600_000, 1), "REJECTED unknown_market"},
		{"no side", limit("ana", "o", btc, 0, 600_000, 1), "REJECTED invalid_command"},
		{"no quantity", limit("ana", "o", btc, buy, 600_000, 0), "REJECTED invalid_quantity"},
		{"negative quantity", limit("ana", "o", btc, buy, 600_000, -1), "REJECTED invalid_quantity"},
		{"largest order", limit("ana", "o", btc, buy, 600_000, 10_000), "OPEN"},
		{"too large", limit("ana", "o", btc, buy, 600_000, 10_001), "REJECTED invalid_quantity"},
		{"no price", limit("ana", "o", btc, buy, 0, 1), "REJECTED invalid_price"},
		{"buy at the band", limit("ana", "o", btc, buy, 606_000, 1), "OPEN"},
		{"buy above the band", limit("ana", "o", btc, buy, 606_001, 1), "REJECTED price_band"},
		{"sell at the band", limit("ana", "o", btc, sell, 594_000, 1), "OPEN"},
		{"sell below the band", limit("ana", "o", btc, sell, 593_999, 1), "REJECTED price_band"},
		{"far buy", limit("ana", "o", btc, buy, 300_000, 1), "OPEN"},
		{"too far buy", limit("ana", "o", btc, buy, 299_999, 1), "REJECTED price_too_far"},
		{"far sell", limit("ana", "o", btc, sell, 900_000, 1), "OPEN"},
		{"too far sell", limit("ana", "o", btc, sell, 900_001, 1), "REJECTED price_too_far"},
		{"huge price", limit("ana", "o", btc, sell, 1<<62, 1), "REJECTED price_too_far"},
		{"poor user", limit("ben", "o", btc, buy, 600_000, 1), "REJECTED insufficient_margin"},
		{"unknown user", limit("nobody", "o", btc, buy, 600_000, 1), "REJECTED insufficient_margin"},
	} {
		h := newHarness(t)
		h.apply(deposit("ana", "d1", 100_000*usdt))
		h.apply(deposit("ben", "d2", 6*usdt))
		h.want(h.apply(tt.cmd), "o", tt.want)
		if lastOrder(h.e.events, "o") != "OPEN" {
			h.wantMoney("ana", 100_000*usdt, 0)
			h.wantMoney("ben", 6*usdt, 0)
		}
	}
}

func TestPlace_LimitsOpenOrdersPerMarket(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 100_000*usdt))
	for i := range maxOpenOrders {
		h.want(h.apply(limit("ana", fmt.Sprint(i), btc, buy, 590_000, 1)), fmt.Sprint(i), "OPEN")
	}
	h.want(h.apply(limit("ana", "more", btc, buy, 590_000, 1)), "more", "REJECTED too_many_orders")
	h.want(h.apply(limit("ana", "other", eth, buy, 290_000, 1)), "other", "OPEN")
}

func TestPlace_RepeatedIDDoesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	h.apply(limit("ana", "o", btc, buy, 590_000, 1))
	before := h.e.Account("ana")

	if events := h.apply(limit("ana", "o", btc, buy, 590_000, 1)); len(events) != 0 {
		t.Errorf("a repeated order produced %v", events)
	}
	// It also stays unknown to the book after it was cancelled.
	h.apply(cancel("ana", "o"))
	if events := h.apply(limit("ana", "o", btc, buy, 590_000, 1)); len(events) != 0 {
		t.Errorf("a repeated order produced %v after it was cancelled", events)
	}
	if before.InOrders == 0 {
		t.Error("the first order reserved nothing")
	}
	h.wantMoney("ana", 1000*usdt, 0)
}
