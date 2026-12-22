package engine

import (
	"testing"

	"crypto-exchange/internal/fixed"
)

func (h *harness) wantMark(symbol string, want fixed.Price) {
	h.t.Helper()
	if got := h.e.Markets[symbol].Mark; got != want {
		h.t.Errorf("the mark price of %s is %d, want %d", symbol, got, want)
	}
}

// quotes puts one order on each side of an empty book.
func (h *harness) quotes(bid, ask int64) {
	h.t.Helper()
	h.apply(cancelAll("ana", btc))
	h.apply(limit("ana", h.id(), btc, buy, bid, 1))
	h.apply(limit("ana", h.id(), btc, sell, ask, 1))
}

func TestMark_AveragesTheDistanceOver30Seconds(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(600_500, 600_700) // The middle is 600 ticks above the index.

	// Every tick moves the average by one sixtieth of what is missing:
	// 600/60 = 10, then 590/60 = 9.83, then 580.17/60 = 9.67.
	for _, want := range []fixed.Price{600_010, 600_019, 600_029} {
		h.apply(indexTick(indexPrice(btc, 600_000)))
		h.wantMark(btc, want)
	}
	for range 57 {
		h.apply(indexTick(indexPrice(btc, 600_000)))
	}
	// After 30 seconds, 1 - (59/60)^60 = 63.5% of the distance is included.
	h.wantMark(btc, 600_381)

	// The other direction is the mirror image.
	h = newTraders(t, "ana")
	h.quotes(599_300, 599_500)
	for _, want := range []fixed.Price{599_990, 599_981, 599_971} {
		h.apply(indexTick(indexPrice(btc, 600_000)))
		h.wantMark(btc, want)
	}
}

func TestMark_HalfTicksCount(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(600_100, 600_141) // The middle is 120.5 ticks above the index.
	h.apply(indexTick(indexPrice(btc, 600_000)))
	if got := h.e.Markets[btc].Basis; got != 2_008_333 { // 120.5 / 60 = 2.008333
		t.Errorf("average = %d millionths, want 2008333", got)
	}
}

func TestMark_StaysWithinHalfAPercent(t *testing.T) {
	t.Parallel()
	for side, want := range map[Side]fixed.Price{Buy: 603_000, Sell: 597_000} {
		h := newTraders(t, "ana")
		middle := 600_000 + 5_500*int64(side)
		h.quotes(middle-100, middle+100)
		for range 400 {
			h.apply(indexTick(indexPrice(btc, 600_000)))
		}
		h.wantMark(btc, want)
	}
}

func TestMark_AnEmptySideCountsAsZero(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(600_500, 600_700)
	h.apply(indexTick(indexPrice(btc, 600_000)))
	h.wantMark(btc, 600_010)

	h.apply(cancelAll("ana", btc))
	h.apply(limit("ana", h.id(), btc, buy, 605_000, 1)) // Only one side.
	h.apply(indexTick(indexPrice(btc, 600_000)))
	h.wantMark(btc, 600_009) // 10 × 59/60 = 9.83
	for range 300 {
		h.apply(indexTick(indexPrice(btc, 600_000)))
	}
	h.wantMark(btc, 600_000)
}

func TestMark_IgnoresOneStrangeTrade(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	h.apply(limit("ana", "far", btc, sell, 606_000, 1))
	h.apply(limit("ben", "b", btc, buy, 606_000, 1)) // 1% too expensive
	h.apply(indexTick(indexPrice(btc, 600_000)))
	h.wantMark(btc, 600_000)
	if h.e.Markets[btc].Last != 606_000 {
		t.Error("the trade didn't happen")
	}
}

func TestMark_AverageSurvivesASnapshot(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(600_500, 600_700)
	h.apply(indexTick(indexPrice(btc, 600_000)))
	h.e = restart(t, h.e)
	h.apply(indexTick(indexPrice(btc, 600_000)))
	h.wantMark(btc, 600_019)
}
