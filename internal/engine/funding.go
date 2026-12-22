package engine

import (
	"maps"
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const reasonFunding = "funding"

// settleFunding makes one side of the market pay the other. The insurance fund
// stands in the middle: it keeps what is lost by rounding, and pays what a
// margin can't.
func (e *Engine) settleFunding(m *market) {
	rate, symbol := m.fundingRate(), m.cfg.Symbol
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_FundingSettled{FundingSettled: &exchangev1.FundingSettled{
		Symbol: symbol, Rate: int64(rate), MarkPrice: int64(m.Mark),
	}}})
	// A settlement that was missed doesn't come back.
	m.FundingAt = (e.Now/m.cfg.FundingEvery + 1) * m.cfg.FundingEvery
	m.PremiumSum, m.PremiumCount = 0, 0
	if rate == 0 {
		return
	}
	for _, userID := range slices.Sorted(maps.Keys(e.Accounts)) {
		h := e.Accounts[userID].Holdings[symbol]
		if h == nil || h.Position.Size == 0 {
			continue
		}
		change := h.Position.funding(m.Mark, rate)
		h.Position.Margin += change
		if h.Liquidation != nil {
			// Its record starts with the margin, and must still add up at the end.
			h.Liquidation.Start.Margin += change
		}
		e.moveMoney(reasonFunding, ledgerInsurance, ledgerMargin(userID, symbol), change)
		e.movePosition(userID, symbol)
		e.emit(&exchangev1.Event{Kind: &exchangev1.Event_FundingPaid{FundingPaid: &exchangev1.FundingPaid{
			UserId: userID, Symbol: symbol, Amount: int64(change), Size: int64(h.Position.Size), Rate: int64(rate), MarkPrice: int64(m.Mark),
		}}})
	}
}

// funding is what a position receives, or pays when it is negative. It can't
// pay more than its margin.
func (p position) funding(mark fixed.Price, rate fixed.PPM) fixed.USDT {
	value := int64(notional(mark, p.abs()))
	if (rate > 0) == (p.Size > 0) {
		return -min(fixed.USDT(mulCeil(value, int64(max(rate, -rate)), fixed.PPMScale)), p.Margin)
	}
	return fixed.USDT(mulFloor(value, int64(max(rate, -rate)), fixed.PPMScale))
}
