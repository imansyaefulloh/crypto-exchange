package engine

import "crypto-exchange/internal/fixed"

const (
	// premiumScale keeps nine digits of a premium: 1% is 10,000,000.
	premiumScale = 1_000_000_000
	// interest is the usual rate, when the book and the index agree: 0.01%.
	interest fixed.PPM = 100
	// maxCorrection is how far the interest can move the premium: 0.05%.
	maxCorrection fixed.PPM = 500
	// maxFunding is the highest rate for one settlement: 0.5%.
	maxFunding fixed.PPM = 5_000
)

// samplePremium records how far the order book is from the index now, as a part
// of the index. A book with an empty side counts as zero.
func (m *market) samplePremium() {
	m.PremiumCount++
	if bid, ask := m.bids.bestPrice(), m.asks.bestPrice(); bid != 0 && ask != 0 {
		premium := int64(bid+ask-2*m.Index) * premiumScale / int64(2*m.Index)
		m.PremiumSum += clamp(premium, premiumScale)
	}
}

// fundingRate is what the settlement would use now. Traders who push the price
// away from the index pay the others, so the price comes back.
func (m *market) fundingRate() fixed.PPM {
	premium := fixed.PPM(m.PremiumSum / max(m.PremiumCount, 1) / (premiumScale / fixed.PPMScale))
	return clamp(premium+clamp(interest-premium, maxCorrection), maxFunding)
}

// scheduleFunding plans the next settlement. The interval counts from 1970, so
// every 8 hours means 00:00, 08:00, and 16:00 UTC.
func (m *market) scheduleFunding(now int64) {
	every := m.cfg.FundingEvery
	switch {
	case every == 0:
		m.FundingAt = 0
	case m.FundingAt == 0 || m.FundingAt > now+every: // The first time, or a shorter interval.
		m.FundingAt = (now/every + 1) * every
	}
}

// clamp limits v to the range from -limit to limit.
func clamp[T ~int64](v, limit T) T { return min(max(v, -limit), limit) }
