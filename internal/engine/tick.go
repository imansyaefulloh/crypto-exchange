package engine

import (
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// maxRise limits the index price to 1,000 times the first one. Calculations
// with prices below this can't overflow.
const maxRise = 1000

// tick handles new index prices. Everything that depends on them happens here.
func (e *Engine) tick(userID string, c *exchangev1.IndexTick) {
	valid := userID == "" && len(c.GetPrices()) > 0 // Only the system may send prices.
	for _, p := range c.GetPrices() {
		m := e.Markets[p.GetSymbol()]
		valid = valid && m != nil && p.GetPrice() > 0 && p.GetPrice() <= int64(m.cfg.IndexPrice)*maxRise
	}
	if !valid {
		e.reject(userID, "", reasonInvalidCommand)
		return
	}
	for _, p := range c.GetPrices() {
		m := e.Markets[p.GetSymbol()]
		m.setIndex(fixed.Price(p.GetPrice()))
		m.samplePremium()
		m.scheduleFunding(e.Now)
		e.emit(&exchangev1.Event{Kind: &exchangev1.Event_PricesChanged{PricesChanged: &exchangev1.PricesChanged{
			Symbol: p.GetSymbol(), IndexPrice: int64(m.Index), MarkPrice: int64(m.Mark),
			FundingRate: int64(m.fundingRate()), NextFundingMs: m.FundingAt,
		}}})
		if m.FundingAt != 0 && e.Now >= m.FundingAt {
			e.settleFunding(m)
		}
		e.checkPositions(p.GetSymbol())
	}
	e.liquidateUnsafe()
	for _, p := range c.GetPrices() {
		e.fireTriggers(p.GetSymbol())
	}
}
