package engine

import (
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func reduceOnly(cmd *exchangev1.Command) *exchangev1.Command {
	cmd.GetPlaceOrder().ReduceOnly = true
	return cmd
}

func TestReduceOnly_ClosesWithoutFreeMoney(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("other", "o", btc, buy, 600_000, 500))
	h.e.Accounts["long"].Available = 0

	// It asks for more than there is, and gets only the position.
	events := h.apply(reduceOnly(marketOrder("long", "close", btc, sell, 500)))

	h.want(events, "close", "FILLED")
	h.wantPosition("long", btc, position{})
	h.wantMoney("long", 597*usdt, 0) // The margin of 600 minus a fee of 3.
}

func TestReduceOnly_NeedsAnOppositePosition(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.want(h.apply(reduceOnly(limit("long", "a", btc, buy, 590_000, 1))), "a", "REJECTED reduce_only")
	h.want(h.apply(reduceOnly(limit("short", "b", btc, sell, 610_000, 1))), "b", "REJECTED reduce_only")
	h.want(h.apply(reduceOnly(limit("other", "c", btc, sell, 610_000, 1))), "c", "REJECTED reduce_only")
	h.want(h.apply(reduceOnly(limit("long", "d", eth, sell, 310_000, 1))), "d", "REJECTED reduce_only")
	h.want(h.apply(reduceOnly(limit("nobody", "e", btc, sell, 610_000, 1))), "e", "REJECTED reduce_only")
	h.want(h.apply(reduceOnly(limit("long", "f", btc, sell, 610_000, 0))), "f", "REJECTED invalid_quantity")
}

func TestReduceOnly_TrimsTheNewestOrdersFirst(t *testing.T) {
	t.Parallel()
	h := open(t)
	before := h.e.Account("long")
	h.apply(reduceOnly(limit("long", "old", btc, sell, 610_000, 60)))
	events := h.apply(reduceOnly(limit("long", "mid", btc, sell, 611_000, 60)))
	h.want(events, "mid", "OPEN reduce_only") // Only 40 were left.
	h.want(h.apply(reduceOnly(limit("long", "new", btc, sell, 612_000, 5))), "new", "CANCELLED reduce_only")
	h.wantMoney("long", before.Available, before.InOrders)

	remaining := func(id string) int64 {
		if o := h.e.Orders[id]; o != nil {
			return int64(o.Remaining)
		}
		return 0
	}
	if remaining("old") != 60 || remaining("mid") != 40 {
		t.Errorf("remaining: old %d, mid %d; want 60 and 40", remaining("old"), remaining("mid"))
	}

	// A normal order takes 50 from the position.
	h.apply(limit("other", "o", btc, buy, 600_000, 50))
	h.apply(limit("long", "x", btc, sell, 600_000, 50))
	if remaining("old") != 50 || remaining("mid") != 0 {
		t.Errorf("after reducing: old %d, mid %d; want 50 and 0", remaining("old"), remaining("mid"))
	}
	if got := h.e.Markets[btc].asks.top(5); len(got) != 1 || got[0].Qty != 50 {
		t.Errorf("book = %v, want 50 lots at one price", got)
	}
}

func TestReduceOnly_AFlipCancelsThem(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(reduceOnly(limit("long", "r", btc, sell, 610_000, 100)))
	h.apply(limit("other", "o", btc, buy, 600_000, 200))
	h.want(h.apply(limit("long", "flip", btc, sell, 600_000, 200)), "r", "CANCELLED reduce_only")
	h.wantPosition("long", btc, position{Size: -100, EntryCost: 6000 * usdt, Margin: 600 * usdt})
}

func TestReduceOnly_ARestingOrderClosesWhenItFills(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(reduceOnly(limit("long", "r", btc, sell, 603_000, 100)))
	h.want(h.apply(limit("other", "o", btc, buy, 603_000, 40)), "r", "PARTIALLY_FILLED")
	h.want(h.apply(limit("other", "o2", btc, buy, 603_000, 90)), "r", "FILLED")
	h.wantPosition("long", btc, position{})
}
