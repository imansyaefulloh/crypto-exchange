package engine

import (
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func indexTick(prices ...*exchangev1.IndexPrice) *exchangev1.Command {
	return &exchangev1.Command{Action: &exchangev1.Command_IndexTick{IndexTick: &exchangev1.IndexTick{Prices: prices}}}
}

func indexPrice(symbol string, price int64) *exchangev1.IndexPrice {
	return &exchangev1.IndexPrice{Symbol: symbol, Price: price}
}

func (h *harness) wantIndex(symbol string, want fixed.Price) {
	h.t.Helper()
	if got := h.e.Markets[symbol].Index; got != want {
		h.t.Errorf("the index price of %s is %d, want %d", symbol, got, want)
	}
}

func TestTick_MovesPrices(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	events := h.apply(indexTick(indexPrice(btc, 610_000), indexPrice(eth, 290_000)))
	h.wantIndex(btc, 610_000)
	h.wantIndex(eth, 290_000)
	if len(events) != 2 || events[0].GetPricesChanged().GetIndexPrice() != 610_000 || events[0].GetPricesChanged().GetMarkPrice() != int64(h.e.Markets[btc].Mark) {
		t.Errorf("events = %v", events)
	}
}

func TestTick_BadPricesChangeNothing(t *testing.T) {
	t.Parallel()
	for name, cmd := range map[string]*exchangev1.Command{
		"no prices":      indexTick(),
		"zero":           indexTick(indexPrice(btc, 610_000), indexPrice(eth, 0)),
		"negative":       indexTick(indexPrice(btc, -1)),
		"far too high":   indexTick(indexPrice(btc, 1<<62)),
		"unknown market": indexTick(indexPrice(btc, 610_000), indexPrice("DOGE", 5)),
		"from a user":    {UserId: "ana", Action: indexTick(indexPrice(btc, 610_000)).GetAction()},
	} {
		h := newHarness(t)
		events := h.apply(cmd)
		if len(events) != 1 || events[0].GetCommandRejected() == nil {
			t.Errorf("%s: events = %v, want a rejection", name, events)
		}
		h.wantIndex(btc, 600_000)
	}
}

func TestTick_SurvivesASnapshot(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(indexTick(indexPrice(btc, 612_345)))
	data, err := h.e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(testMarkets, data)
	if err != nil || restored.Markets[btc].Index != 612_345 {
		t.Errorf("restored %+v, %v", restored.Markets[btc], err)
	}
}
