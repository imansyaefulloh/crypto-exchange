package engine

import (
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func withTriggers(cmd *exchangev1.Command, takeProfit, stopLoss int64) *exchangev1.Command {
	cmd.GetPlaceOrder().TakeProfit, cmd.GetPlaceOrder().StopLoss = takeProfit, stopLoss
	return cmd
}

func TestOrderTriggers_StartAtTheFirstFill(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	events := h.apply(withTriggers(limit("ana", "a", btc, buy, 595_000, 100), 620_000, 580_000))
	h.wantTriggers(events)
	if o := events[0].GetOrderChanged(); o.GetTakeProfit() != 620_000 || o.GetStopLoss() != 580_000 {
		t.Errorf("order = %v, want it to show its triggers", o)
	}
	h.e = restart(t, h.e)
	h.wantTriggers(h.apply(limit("ben", "b1", btc, sell, 598_000, 10))) // Too expensive for ana.
	h.wantTriggers(h.apply(limit("ben", "b2", btc, sell, 595_000, 10)), "ana TAKE_PROFIT 620000 ACTIVE", "ana STOP_LOSS 580000 ACTIVE")

	// Ana changes her mind. The next fill of the same order must respect that.
	h.apply(setTriggers("ana", btc, 0, 585_000))
	h.wantTriggers(h.apply(limit("ben", "b3", btc, sell, 595_000, 10)))
	if v := h.e.Account("ana").Positions[0]; v.TakeProfit != 0 || v.StopLoss != 585_000 || v.Size != 20 {
		t.Errorf("position = %+v", v)
	}
}

func TestOrderTriggers_ReplaceOnlyTheirOwnKind(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 650_000, 560_000))
	h.apply(limit("other", "o", btc, sell, 600_000, 10))
	h.wantTriggers(h.apply(withTriggers(marketOrder("long", "more", btc, buy, 10), 0, 570_000)),
		"long STOP_LOSS 560000 CANCELLED replaced", "long STOP_LOSS 570000 ACTIVE")
	if v := h.e.Account("long").Positions[0]; v.TakeProfit != 650_000 || v.StopLoss != 570_000 {
		t.Errorf("position = %+v", v)
	}
}

func TestOrderTriggers_OnlyWhenThePositionGrows(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 650_000, 560_000))
	h.apply(limit("other", "o", btc, buy, 600_000, 200))
	// These would be right for a short position. The order only reduces the long one.
	h.wantTriggers(h.apply(withTriggers(limit("long", "less", btc, sell, 600_000, 40), 550_000, 640_000)))

	// This one closes it and opens a short position.
	h.wantTriggers(h.apply(withTriggers(limit("long", "flip", btc, sell, 600_000, 100), 550_000, 640_000)),
		"long TAKE_PROFIT 650000 CANCELLED position_closed", "long STOP_LOSS 560000 CANCELLED position_closed",
		"long TAKE_PROFIT 550000 ACTIVE", "long STOP_LOSS 640000 ACTIVE")
	h.wantPosition("long", btc, position{Size: -40, EntryCost: 2400 * usdt, Margin: 240 * usdt})
}

func TestOrderTriggers_WrongSideIsRejected(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		cmd  *exchangev1.Command
		take int64
		stop int64
		ok   bool
	}{
		// A limit order is compared with its own price, not with the mark price.
		"buy limit":               {limit("ana", "x", btc, buy, 590_000, 1), 595_000, 580_000, true},
		"buy limit, take low":     {limit("ana", "x", btc, buy, 590_000, 1), 590_000, 0, false},
		"buy limit, stop high":    {limit("ana", "x", btc, buy, 590_000, 1), 0, 595_000, false},
		"sell limit":              {limit("ana", "x", btc, sell, 610_000, 1), 605_000, 620_000, true},
		"sell limit, take high":   {limit("ana", "x", btc, sell, 610_000, 1), 615_000, 0, false},
		"sell limit, stop low":    {limit("ana", "x", btc, sell, 610_000, 1), 0, 605_000, false},
		"buy market":              {marketOrder("ana", "x", btc, buy, 1), 600_001, 599_999, true},
		"buy market, take low":    {marketOrder("ana", "x", btc, buy, 1), 600_000, 0, false},
		"sell market, stop low":   {marketOrder("ana", "x", btc, sell, 1), 0, 600_000, false},
		"negative":                {marketOrder("ana", "x", btc, buy, 1), 0, -1, false},
		"reduce-only never opens": {reduceOnly(limit("ana", "x", btc, sell, 610_000, 1)), 600_000, 0, false},
	} {
		h := newTraders(t, "ana", "ben")
		h.apply(limit("ben", "ask", btc, sell, 600_000, 5))
		if tt.cmd.GetPlaceOrder().GetReduceOnly() {
			h.apply(limit("ana", "first", btc, buy, 600_000, 5))
		}
		if tt.cmd.GetPlaceOrder().GetSide() == sell && tt.cmd.GetPlaceOrder().GetPrice() == 0 {
			h.apply(cancelAll("ben", btc))
			h.apply(limit("ben", "bid", btc, buy, 600_000, 5))
		}
		got := lastOrder(h.apply(withTriggers(tt.cmd, tt.take, tt.stop)), "x")
		if rejected := got == "REJECTED invalid_trigger"; rejected == tt.ok {
			t.Errorf("%s: order is %q", name, got)
		}
	}
}

func TestOrderTriggers_CancelledOrdersLeaveNothing(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	h.apply(withTriggers(limit("ana", "a", btc, buy, 595_000, 10), 620_000, 580_000))
	h.wantTriggers(h.apply(cancel("ana", "a")))
	h.apply(limit("ana", "b", btc, buy, 595_000, 10))
	h.wantTriggers(h.apply(limit("ben", "c", btc, sell, 595_000, 10)))
	if v := h.e.Account("ana").Positions[0]; v.TakeProfit != 0 || v.StopLoss != fixed.Price(0) {
		t.Errorf("position = %+v", v)
	}
}

func TestOrderTriggers_NotWhileThePositionIsClosing(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 0, 599_000))
	h.apply(withTriggers(limit("long", "more", btc, buy, 595_000, 10), 650_000, 560_000))
	h.tick(599_000) // Nobody buys except "more" itself, which has to give way.
	h.apply(withTriggers(limit("long", "again", btc, buy, 595_000, 10), 650_000, 560_000))
	h.wantTriggers(h.apply(limit("other", "o", btc, sell, 595_000, 10)))
	if v := h.e.Account("long").Positions[0]; v.Size != 110 || !v.Closing || v.TakeProfit != 0 || v.StopLoss != 0 {
		t.Errorf("position = %+v", v)
	}
}
