package engine

import (
	"fmt"
	"slices"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func setTriggers(user, symbol string, takeProfit, stopLoss int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_SetTriggers{SetTriggers: &exchangev1.SetTriggers{
		Symbol: symbol, TakeProfit: takeProfit, StopLoss: stopLoss,
	}}}
}

// changedTriggers lists changes as "ana TAKE_PROFIT 610000 ACTIVE".
func changedTriggers(events []*exchangev1.Event) []string {
	var got []string
	for _, ev := range events {
		if c := ev.GetTriggerChanged(); c != nil {
			text := fmt.Sprint(c.GetUserId(), " ", c.GetKind().String()[len("TRIGGER_KIND_"):], " ", c.GetPrice(), " ", c.GetStatus().String()[len("TRIGGER_STATUS_"):])
			if c.GetReason() != "" {
				text += " " + c.GetReason()
			}
			got = append(got, text)
		}
	}
	return got
}

func (h *harness) wantTriggers(events []*exchangev1.Event, want ...string) {
	h.t.Helper()
	if got := changedTriggers(events); !slices.Equal(got, want) {
		h.t.Errorf("triggers changed: %q\nwant %q", got, want)
	}
}

func (h *harness) tick(price int64) []*exchangev1.Event {
	h.t.Helper()
	return h.apply(indexTick(indexPrice(btc, price)))
}

func TestTriggers_AllFourDirections(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		user        string
		take, stop  int64
		quiet, fire int64
		kind        string
	}{
		{"long", 610_000, 590_000, 609_999, 610_000, "TAKE_PROFIT 610000"},
		{"long", 610_000, 590_000, 590_001, 590_000, "STOP_LOSS 590000"},
		{"short", 590_000, 610_000, 590_001, 590_000, "TAKE_PROFIT 590000"},
		{"short", 590_000, 610_000, 609_999, 610_000, "STOP_LOSS 610000"},
	} {
		t.Run(tt.user+" "+tt.kind, func(t *testing.T) {
			t.Parallel()
			h := open(t)
			h.wantTriggers(h.apply(setTriggers(tt.user, btc, tt.take, tt.stop)),
				fmt.Sprintf("%s TAKE_PROFIT %d ACTIVE", tt.user, tt.take), fmt.Sprintf("%s STOP_LOSS %d ACTIVE", tt.user, tt.stop))
			h.wantTriggers(h.tick(tt.quiet))
			side := buy
			if tt.user == "short" {
				side = sell
			}
			h.apply(limit("other", "o", btc, side, tt.fire, 100))

			events := h.tick(tt.fire)

			other := fmt.Sprintf("%s STOP_LOSS %d CANCELLED other_triggered", tt.user, tt.stop)
			if tt.fire == tt.stop {
				other = fmt.Sprintf("%s TAKE_PROFIT %d CANCELLED other_triggered", tt.user, tt.take)
			}
			h.wantTriggers(events, tt.user+" "+tt.kind+" TRIGGERED", other)
			h.wantPosition(tt.user, btc, position{})
			for _, ev := range events {
				if trade := ev.GetTrade(); trade != nil && trade.GetTaker().GetFee() != tt.fire*100*100/2000 {
					t.Errorf("trade = %v, want the normal taker fee", trade)
				}
			}
		})
	}
}

func TestTriggers_WrongSideAndOtherMistakes(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 610_000, 0))
	for name, tt := range map[string]struct {
		cmd  *exchangev1.Command
		want string
	}{
		"take-profit below":  {setTriggers("long", btc, 599_999, 0), "invalid_trigger"},
		"take-profit at":     {setTriggers("long", btc, 600_000, 0), "invalid_trigger"},
		"stop-loss above":    {setTriggers("long", btc, 0, 600_001), "invalid_trigger"},
		"stop-loss at":       {setTriggers("long", btc, 0, 600_000), "invalid_trigger"},
		"one good, one bad":  {setTriggers("long", btc, 620_000, 700_000), "invalid_trigger"},
		"short, take-profit": {setTriggers("short", btc, 600_001, 0), "invalid_trigger"},
		"short, stop-loss":   {setTriggers("short", btc, 0, 599_999), "invalid_trigger"},
		"negative":           {setTriggers("long", btc, 0, -5), "invalid_trigger"},
		"huge":               {setTriggers("long", btc, 1<<62, 0), "invalid_trigger"},
		"no position":        {setTriggers("other", btc, 610_000, 0), "no_position"},
		"other market":       {setTriggers("long", eth, 310_000, 0), "no_position"},
		"unknown market":     {setTriggers("long", "DOGE", 5, 0), "unknown_market"},
		"unknown user":       {setTriggers("nobody", btc, 610_000, 0), "no_position"},
		"nobody":             {setTriggers("", btc, 610_000, 0), "invalid_command"},
	} {
		if got := rejection(h.apply(tt.cmd)); got != tt.want {
			t.Errorf("%s: rejected with %q, want %q", name, got, tt.want)
		}
	}
	if v := h.e.Account("long").Positions[0]; v.TakeProfit != 610_000 || v.StopLoss != 0 {
		t.Errorf("a refused command changed the triggers: %+v", v)
	}
}

func TestTriggers_ReplaceAndRemove(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 610_000, 590_000))
	h.wantTriggers(h.apply(setTriggers("long", btc, 610_000, 590_000)))
	h.wantTriggers(h.apply(setTriggers("long", btc, 620_000, 590_000)),
		"long TAKE_PROFIT 610000 CANCELLED replaced", "long TAKE_PROFIT 620000 ACTIVE")
	h.wantTriggers(h.apply(setTriggers("long", btc, 0, 590_000)), "long TAKE_PROFIT 620000 CANCELLED cancelled_by_user")
	h.wantTriggers(h.tick(620_000))
	h.wantTriggers(h.apply(setTriggers("long", btc, 0, 0)), "long STOP_LOSS 590000 CANCELLED cancelled_by_user")
	h.wantTriggers(h.tick(590_000))
	h.wantPosition("long", btc, position{Size: 100, EntryCost: 6000 * usdt, Margin: 600 * usdt})
}

func TestTriggers_RetryUntilThePositionIsClosed(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 0, 590_000))
	h.apply(limit("other", "o1", btc, buy, 595_000, 30))

	h.wantTriggers(h.tick(590_000), "long STOP_LOSS 590000 TRIGGERED")
	h.wantPosition("long", btc, position{Size: 70, EntryCost: 4200 * usdt, Margin: 420 * usdt})
	if got := rejection(h.apply(setTriggers("long", btc, 700_000, 0))); got != "position_closing" {
		t.Errorf("new triggers while closing: %q", got)
	}
	if events := h.tick(590_000); len(events) != 1 { // Only the prices.
		t.Errorf("nobody wants to trade, but got %v", events)
	}
	h.e = restart(t, h.e)
	h.apply(limit("other", "o2", btc, buy, 595_000, 200))
	// The price is good again, but the decision to close stays.
	events := h.tick(600_000)
	h.wantPosition("long", btc, position{})
	for _, ev := range events {
		if o := ev.GetOrderChanged(); o != nil && o.GetUserId() == "long" && (o.GetReason() != "stop_loss" || !o.GetReduceOnly() || o.GetQty() != 70) {
			t.Errorf("order = %v", o)
		}
	}
	// A new position doesn't inherit anything.
	h.apply(limit("long", "again", btc, sell, 600_000, 1))
	h.apply(limit("other", "o3", btc, buy, 600_000, 1))
	if events := h.tick(600_000); len(events) != 1 {
		t.Errorf("the new position was touched: %v", events)
	}
}

// Meeting an own order usually stops an order. A stop-loss must still work.
func TestTriggers_OwnOrdersGiveWay(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 0, 599_000))
	h.apply(limit("long", "more", btc, buy, 598_500, 10))
	h.apply(limit("long", "far", btc, buy, 580_000, 10))
	h.apply(limit("other", "o", btc, buy, 598_000, 100))
	events := h.tick(599_000)
	h.want(events, "more", "CANCELLED self_trade")
	h.want(events, "far", "")
	h.wantPosition("long", btc, position{})
}

func TestTriggers_LeaveWithThePosition(t *testing.T) {
	t.Parallel()
	for name, qty := range map[string]int64{"closed": 100, "flipped": 150} {
		h := open(t)
		h.apply(setTriggers("long", btc, 610_000, 590_000))
		h.apply(limit("other", "o", btc, buy, 600_000, 300))
		h.wantTriggers(h.apply(limit("long", "part", btc, sell, 600_000, 1)))
		h.wantTriggers(h.apply(limit("long", "x", btc, sell, 600_000, qty-1)),
			"long TAKE_PROFIT 610000 CANCELLED position_closed", "long STOP_LOSS 590000 CANCELLED position_closed")
		if events := h.tick(590_000); len(changedTriggers(events)) != 0 {
			t.Errorf("%s: old triggers fired: %v", name, events)
		}
	}
}

func TestTriggers_LiquidationWins(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(setTriggers("long", btc, 0, 550_000))
	h.apply(limit("other", "o", btc, buy, 595_000, 100))
	events := h.tick(540_000)
	h.wantTriggers(events, "long STOP_LOSS 550000 CANCELLED liquidation")
	if found := liquidations(events); len(found) != 2 || !found[1].GetFinished() {
		t.Errorf("liquidations = %v", found)
	}
}

func TestTriggers_ManyPositionsAlwaysInTheSameOrder(t *testing.T) {
	t.Parallel()
	users := []string{"a", "b", "c", "d", "e"}
	h := newTraders(t, append([]string{"other"}, users...)...)
	for _, u := range users {
		h.apply(limit("other", "s"+u, btc, sell, 600_000, 10))
		h.apply(limit(u, "b"+u, btc, buy, 600_000, 10))
		h.apply(setTriggers(u, btc, 0, 595_000))
	}
	h.apply(limit("other", "o", btc, buy, 595_000, 25))
	events := h.tick(595_000)
	var got []string
	for _, ev := range events {
		if trade := ev.GetTrade(); trade != nil {
			got = append(got, fmt.Sprint(trade.GetTaker().GetUserId(), trade.GetQty()))
		}
	}
	if want := []string{"a10", "b10", "c5"}; !slices.Equal(got, want) {
		t.Errorf("trades = %q, want %q", got, want)
	}
}
