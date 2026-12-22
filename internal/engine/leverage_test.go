package engine

import (
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func setLeverage(user, symbol string, leverage int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_SetLeverage{
		SetLeverage: &exchangev1.SetLeverage{Symbol: symbol, Leverage: leverage},
	}}
}

func TestLeverage_AppliesToTheNextOrder(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	events := h.apply(setLeverage("ana", btc, 50))
	if got := events[0].GetLeverageChanged(); got.GetUserId() != "ana" || got.GetSymbol() != btc || got.GetLeverage() != 50 {
		t.Errorf("event = %v", events[0])
	}
	h.apply(limit("ben", "b", btc, sell, 600_000, 100))
	h.apply(limit("ana", "a", btc, buy, 600_000, 100))
	h.wantPosition("ana", btc, position{Size: 100, EntryCost: 6000 * usdt, Margin: 120 * usdt})
}

func TestLeverage_Refused(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("other", "o", btc, buy, 590_000, 1))
	for _, tt := range []struct {
		cmd  *exchangev1.Command
		want string
	}{
		{setLeverage("long", btc, 5), "leverage_in_use"},  // has a position
		{setLeverage("other", btc, 5), "leverage_in_use"}, // has an open order
		{setLeverage("other", eth, 0), "invalid_leverage"},
		{setLeverage("other", eth, 51), "invalid_leverage"},
		{setLeverage("other", "DOGE", 5), "unknown_market"},
		{setLeverage("", eth, 5), "invalid_command"},
	} {
		if got := rejection(h.apply(tt.cmd)); got != tt.want {
			t.Errorf("%v: rejected with %q, want %q", tt.cmd, got, tt.want)
		}
	}
	h.apply(setLeverage("long", eth, 1)) // The other market isn't affected.
	if got := h.e.Accounts["long"].Holdings[eth].Leverage; got != 1 {
		t.Errorf("leverage = %d, want 1", got)
	}
}
