package engine

import (
	"testing"

	"crypto-exchange/internal/fixed"
)

const eightHours = 8 * 3600 * 1000

func TestFundingRate_HandCalculatedValues(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		bid, ask int64 // around an index of 600,000
		want     fixed.PPM
	}{
		// The usual interest of 0.01% wins while the premium is small.
		{"no premium", 599_900, 600_100, 100},
		{"small premium: 0.03% + (0.01% - 0.03%)", 600_080, 600_280, 100},
		{"small discount: -0.04% + (0.01% + 0.04%)", 599_660, 599_860, 100},
		// Beyond that, the correction is limited to 0.05%.
		{"premium: 0.1% - 0.05%", 600_500, 600_700, 500},
		{"discount: -0.1% + 0.05%", 599_300, 599_500, -500},
		{"half ticks: 0.100083%, rounded to 0.1%", 600_500, 600_701, 500},
		// The final rate is at most 0.5%.
		{"capped premium: 0.9% - 0.05%", 605_300, 605_500, 5_000},
		{"capped discount: -0.9% + 0.05%", 594_500, 594_700, -5_000},
	} {
		h := newTraders(t, "ana")
		h.quotes(tt.bid, tt.ask)
		for range 3 {
			h.tick(600_000)
		}
		if got := h.e.Markets[btc].fundingRate(); got != tt.want {
			t.Errorf("%s: rate = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestFundingRate_IsTheAverageOfAllTicks(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(601_100, 601_300) // 0.2%
	h.tick(600_000)
	h.e = restart(t, h.e)
	h.quotes(600_500, 600_700) // 0.1%
	h.tick(600_000)
	if got := h.e.Markets[btc].fundingRate(); got != 1_000 { // 0.15% - 0.05%
		t.Errorf("rate = %d, want 1000", got)
	}
	// An empty side counts as zero: (0.2 + 0.1 + 0) / 3 = 0.1%.
	h.apply(cancelAll("ana", btc))
	h.apply(limit("ana", h.id(), btc, buy, 605_000, 1))
	h.tick(600_000)
	if got := h.e.Markets[btc].fundingRate(); got != 500 {
		t.Errorf("rate = %d, want 500", got)
	}
	if got := h.e.Markets[eth].fundingRate(); got != 100 {
		t.Errorf("rate of the market without ticks = %d, want 100", got)
	}
}

func TestFundingRate_IsPartOfThePrices(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.quotes(600_500, 600_700)
	p := h.tick(600_000)[0].GetPricesChanged()
	if p.GetFundingRate() != 500 || p.GetNextFundingMs() != eightHours {
		t.Errorf("prices = %v", p)
	}
	if v := h.e.MarketViews()[0]; v.FundingRate != 500 || v.NextFunding != eightHours {
		t.Errorf("market = %+v", v)
	}
}

// Nothing may overflow when the price moves as far as it ever can.
func TestFundingRate_ExtremePrices(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.apply(deposit("ana", "more", 900_000_000*usdt))
	h.tick(600_000 * maxRise)
	h.quotes(599_000_000, 601_000_000)
	for range 100 {
		h.tick(1)
	}
	if got := h.e.Markets[btc].fundingRate(); got != 5_000 {
		t.Errorf("rate = %d, want the highest", got)
	}
}
