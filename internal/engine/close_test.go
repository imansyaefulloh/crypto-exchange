package engine

import (
	"testing"

	"crypto-exchange/internal/fixed"
)

// open gives "long" a long position of 0.1 BTC at 60,000 and "short" the other
// side. Both use 10x leverage, so each has a margin of 600 USDT.
func open(t *testing.T) *harness {
	t.Helper()
	h := newTraders(t, "long", "short", "other")
	h.apply(limit("short", "s", btc, sell, 600_000, 100))
	h.apply(limit("long", "l", btc, buy, 600_000, 100))
	return h
}

// setMark moves the price, so that orders far from 60,000 are allowed.
func (h *harness) setMark(symbol string, price fixed.Price) { h.e.Markets[symbol].Mark = price }

func TestClose_PaysOutProfit(t *testing.T) {
	t.Parallel()
	h := open(t)
	before := h.e.Account("long").Available
	h.apply(limit("other", "o", btc, buy, 606_000, 100))

	events := h.apply(limit("long", "close", btc, sell, 606_000, 100))

	// Bought for 6,000 and sold for 6,060. The fee is 0.05% of that.
	fill := events[0].GetTrade().GetTaker()
	if fill.GetRealizedPnl() != 60*usdt || fill.GetFee() != 3_030_000 {
		t.Errorf("fill = %v, want a profit of 60 and a fee of 3.03", fill)
	}
	h.wantPosition("long", btc, position{})
	h.wantMoney("long", before+660*usdt-3_030_000, 0)
	// The short position is still open and loses what the long one has won.
	if got := h.e.House[ledgerClearing]; got != -60*usdt {
		t.Errorf("clearing = %s, want -60", got)
	}
}

func TestClose_PartRoundsDown(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	// Three lots of 30.0001 USDT: a cost of 90.0003 and a margin of 9.00003.
	h.apply(limit("ben", "b", eth, sell, 300_001, 3))
	h.apply(limit("ana", "a", eth, buy, 300_001, 3))
	h.wantPosition("ana", eth, position{Size: 3, EntryCost: 90_000_300, Margin: 9_000_030})
	h.apply(limit("ben", "b2", eth, buy, 300_001, 1)) // Closes one third of ben's.
	h.apply(limit("ana", "a2", eth, sell, 300_001, 1))
	h.wantPosition("ana", eth, position{Size: 2, EntryCost: 60_000_200, Margin: 6_000_020})
	h.wantPosition("ben", eth, position{Size: -2, EntryCost: 60_000_200, Margin: 6_000_020})

	// 200 millionths don't divide by seven. The rest stays in the position.
	h.e.Accounts["ana"].Holdings[eth].Position = position{Size: 7, EntryCost: 200, Margin: 100}
	h.apply(limit("ben", "b3", eth, buy, 300_001, 1))
	h.apply(limit("ana", "a3", eth, sell, 300_001, 1))
	h.wantPosition("ana", eth, position{Size: 6, EntryCost: 172, Margin: 86})
}

func TestClose_FlipOpensTheOtherSide(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("other", "o", btc, buy, 600_000, 150))
	h.apply(limit("long", "flip", btc, sell, 600_000, 150))
	// 100 lots closed the long position, and 50 opened a short one.
	h.wantPosition("long", btc, position{Size: -50, EntryCost: 3000 * usdt, Margin: 300 * usdt})
	// Fees: 3 for opening, 3 for closing, and 1.5 for the new position.
	h.wantMoney("long", 10_000*usdt-300*usdt-7_500_000, 0)
}

func TestClose_LossesStopAtTheMargin(t *testing.T) {
	t.Parallel()
	h := open(t)
	before := h.e.Account("long").Available
	fund := h.e.House[ledgerInsurance]
	h.setMark(btc, 539_000)
	h.apply(limit("other", "o", btc, buy, 539_000, 100))

	// The loss is 610, but the margin only 600. The fund pays 10.
	events := h.apply(limit("long", "close", btc, sell, 539_000, 100))

	if fill := events[0].GetTrade().GetTaker(); fill.GetRealizedPnl() != -610*usdt || fill.GetFee() != 0 {
		t.Errorf("fill = %v, want a loss of 610 without a fee", fill)
	}
	h.wantPosition("long", btc, position{})
	h.wantMoney("long", before, 0)
	if got := fund - h.e.House[ledgerInsurance]; got != 10*usdt {
		t.Errorf("the fund paid %s, want 10", got)
	}
}

func TestClose_PartUsesTheRestOfTheMarginBeforeTheFund(t *testing.T) {
	t.Parallel()
	h := open(t)
	before := h.e.Account("long").Available
	fund := h.e.House[ledgerInsurance]
	h.setMark(btc, 539_000)
	h.apply(limit("other", "o", btc, buy, 539_000, 50))
	h.apply(limit("long", "half", btc, sell, 539_000, 50))
	// Half of the position loses 305. Its share of the margin is 300, and the
	// other half still has some, so the fund isn't needed.
	h.wantPosition("long", btc, position{Size: 50, EntryCost: 3000 * usdt, Margin: 295 * usdt})
	h.wantMoney("long", before, 0)
	if h.e.House[ledgerInsurance] != fund {
		t.Error("the insurance fund paid although the position still had margin")
	}
}
