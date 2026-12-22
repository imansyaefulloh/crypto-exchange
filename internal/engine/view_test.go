package engine

import (
	"testing"

	"crypto-exchange/internal/fixed"
)

func TestAccount_ShowsPositions(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.setMark(btc, 590_000)
	// The liquidation price of the long is the worked example in the spec. The
	// one of the short is (6000 + 600) / 0.1005 = 65,671.64, rounded up.
	for user, want := range map[string]PositionView{
		"long":  {Symbol: btc, Size: 100, Entry: 600_000, Mark: 590_000, Margin: 600 * usdt, PnL: -100 * usdt, Leverage: 10, Liquidation: 542_713},
		"short": {Symbol: btc, Size: -100, Entry: 600_000, Mark: 590_000, Margin: 600 * usdt, PnL: 100 * usdt, Leverage: 10, Liquidation: 656_717},
	} {
		if got := h.e.Account(user).Positions; len(got) != 1 || got[0] != want {
			t.Errorf("%s = %+v, want %+v", user, got, want)
		}
	}
	if got := h.e.Account("other").Positions; len(got) != 0 {
		t.Errorf("a user without a position has %+v", got)
	}
}

func TestLiquidationPrice_CannotBeNegative(t *testing.T) {
	t.Parallel()
	p := position{Size: 1, EntryCost: 100, Margin: 101}
	if got := p.liquidationPrice(5000); got != fixed.Price(0) {
		t.Errorf("got %d, want 0", got)
	}
}
