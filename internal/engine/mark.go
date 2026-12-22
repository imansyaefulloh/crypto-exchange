package engine

import "crypto-exchange/internal/fixed"

const (
	// basisTicks makes the average follow the last 30 seconds: there are two
	// index ticks per second.
	basisTicks = 60
	// basisLimit is how far the mark price may be from the index: 0.5%.
	basisLimit fixed.PPM = 5_000
	// basisScale keeps six more digits for the average than for prices.
	basisScale = 1_000_000
)

// setIndex takes a new index price and calculates the mark price. That is the
// index plus the usual distance between the index and our own order book. One
// strange order or trade can hardly change it, and only the mark price decides
// about liquidations.
func (m *market) setIndex(index fixed.Price) {
	m.Index = index
	var distance int64
	if bid, ask := m.bids.bestPrice(), m.asks.bestPrice(); bid != 0 && ask != 0 {
		// The middle can lie between two ticks, so half of the scale is used
		// for the sum of both prices.
		distance = int64(bid+ask-2*index) * (basisScale / 2)
	}
	m.Basis += (distance - m.Basis) / basisTicks

	limit := mulFloor(int64(index), int64(basisLimit), fixed.PPMScale)
	m.Mark = index + fixed.Price(min(max(m.Basis/basisScale, -limit), limit))
}
