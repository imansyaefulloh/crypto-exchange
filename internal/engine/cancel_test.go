package engine

import (
	"slices"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func cancel(user, id string) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_CancelOrder{
		CancelOrder: &exchangev1.CancelOrder{OrderId: id},
	}}
}

func cancelAll(user, symbol string) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_CancelAllOrders{
		CancelAllOrders: &exchangev1.CancelAllOrders{Symbol: symbol},
	}}
}

func TestCancel_ReleasesTheExactReserve(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	h.apply(limit("ana", "o1", eth, buy, 300_001, 1))
	h.apply(limit("ana", "o2", btc, buy, 590_000, 7))
	first := h.e.Account("ana").InOrders

	h.want(h.apply(cancel("ana", "o2")), "o2", "CANCELLED cancelled_by_user")
	if got := h.e.Account("ana").InOrders; got != 3_015_011 || got >= first {
		t.Errorf("%s stays reserved, want 3.015011", got)
	}
	h.apply(cancel("ana", "o1"))
	h.wantMoney("ana", 1000*usdt, 0)
	if h.e.Markets[btc].bids.best() != nil || len(h.e.Orders) != 0 {
		t.Error("the book still has orders")
	}
}

func TestCancel_RefusesOrdersThatArentYours(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	h.apply(limit("ana", "o", btc, buy, 590_000, 1))

	for name, cmd := range map[string]*exchangev1.Command{
		"somebody else": cancel("ben", "o"), "unknown": cancel("ana", "x"),
	} {
		if got := rejection(h.apply(cmd)); got != "order_not_found" {
			t.Errorf("%s: rejected with %q", name, got)
		}
	}
	h.apply(cancel("ana", "o"))
	if got := rejection(h.apply(cancel("ana", "o"))); got != "order_not_found" {
		t.Errorf("finished order: rejected with %q", got)
	}
}

func TestCancelAll_WorksInAFixedOrder(t *testing.T) {
	t.Parallel()
	for range 20 { // Go starts every loop over a map somewhere else.
		h := newHarness(t)
		h.apply(deposit("ana", "d", 1000*usdt))
		h.apply(deposit("ben", "d2", 1000*usdt))
		h.apply(limit("ana", "e1", eth, buy, 290_000, 1))
		h.apply(limit("ana", "b1", btc, buy, 580_000, 1))
		h.apply(limit("ben", "x", btc, buy, 580_000, 1))
		h.apply(limit("ana", "b2", btc, buy, 590_000, 1))
		h.apply(limit("ana", "e2", eth, sell, 310_000, 1))

		var got []string
		for _, ev := range h.apply(cancelAll("ana", "")) {
			if o := ev.GetOrderChanged(); o != nil {
				got = append(got, o.GetOrderId())
			}
		}
		if want := []string{"b1", "b2", "e1", "e2"}; !slices.Equal(got, want) {
			t.Fatalf("cancelled %v, want %v", got, want)
		}
		h.wantMoney("ana", 1000*usdt, 0)
		if h.e.Orders["x"] == nil {
			t.Fatal("cancelled somebody else's order")
		}
	}
}

func TestCancelAll_CanBeLimitedToOneMarket(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d", 1000*usdt))
	h.apply(limit("ana", "e", eth, buy, 290_000, 1))
	h.apply(limit("ana", "b", btc, buy, 580_000, 1))
	h.apply(cancelAll("ana", btc))
	if h.e.Orders["b"] != nil || h.e.Orders["e"] == nil {
		t.Errorf("open orders: %v", h.e.Orders)
	}
}
