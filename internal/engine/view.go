package engine

import (
	"maps"
	"slices"

	"crypto-exchange/internal/fixed"
)

// PositionView is a copy of a position with the values that depend on the
// current mark price.
type PositionView struct {
	Symbol   string
	Size     fixed.Qty
	Entry    fixed.Price // The average, rounded to a whole tick.
	Mark     fixed.Price
	Margin   fixed.USDT
	PnL      fixed.USDT // Not realized yet.
	Leverage int64
	// Liquidation is the estimated price at which the position is closed by
	// force. It is zero when the price can't fall that far.
	Liquidation fixed.Price
	// Both are zero when they aren't set.
	TakeProfit, StopLoss fixed.Price
	// Closing means that a trigger or a liquidation is closing the position.
	Closing bool
}

func (e *Engine) positionViews(a *account) []PositionView {
	var views []PositionView
	for _, symbol := range slices.Sorted(maps.Keys(a.Holdings)) {
		h, m := a.Holdings[symbol], e.Markets[symbol]
		p := h.Position
		if p.Size == 0 {
			continue
		}
		view := PositionView{
			Symbol: symbol, Size: p.Size, Mark: m.Mark, Margin: p.Margin, Leverage: h.Leverage,
			Entry:       fixed.Price((int64(p.EntryCost) + oneTick(p.abs())/2) / oneTick(p.abs())),
			PnL:         p.pnl(m.Mark),
			Liquidation: p.liquidationPrice(m.cfg.Maintenance),
			Closing:     h.Closing != "" || h.Liquidation != nil,
		}
		if h.TakeProfit != nil {
			view.TakeProfit = h.TakeProfit.Price
		}
		if h.StopLoss != nil {
			view.StopLoss = h.StopLoss.Price
		}
		views = append(views, view)
	}
	return views
}

// oneTick is how much the value of a position changes when the price moves by
// one tick.
func oneTick(qty fixed.Qty) int64 { return int64(notional(1, qty)) }

// pnl is the profit or loss if the position closed at this price.
func (p position) pnl(price fixed.Price) fixed.USDT {
	return (notional(price, p.abs()) - p.EntryCost) * fixed.USDT(p.side())
}

// liquidationPrice is where margin plus profit equals the maintenance margin.
// It is only shown to users, and rounds away from them.
func (p position) liquidationPrice(maintenance fixed.PPM) fixed.Price {
	perTick := oneTick(p.abs())
	if p.side() == Buy {
		return fixed.Price(mulFloor(max(int64(p.EntryCost-p.Margin), 0), fixed.PPMScale, perTick*int64(fixed.PPMScale-maintenance)))
	}
	return fixed.Price(mulCeil(int64(p.EntryCost+p.Margin), fixed.PPMScale, perTick*int64(fixed.PPMScale+maintenance)))
}

// MarketUse is what a user has set up in one market.
type MarketUse struct {
	Symbol     string
	Leverage   int64
	OpenOrders int
}

func marketUses(a *account) []MarketUse {
	var uses []MarketUse
	for _, symbol := range slices.Sorted(maps.Keys(a.Holdings)) {
		h := a.Holdings[symbol]
		uses = append(uses, MarketUse{symbol, h.Leverage, len(h.orders)})
	}
	return uses
}

// OpenInterest adds up all positions of one market. Both sides must be equal,
// because every trade has a buyer and a seller.
type OpenInterest struct {
	Symbol      string
	Long, Short fixed.Qty
	PnL         fixed.USDT
}

// OpenInterest returns the totals of all markets, sorted by symbol.
func (e *Engine) OpenInterest() []OpenInterest {
	totals := make([]OpenInterest, 0, len(e.Markets))
	for _, symbol := range slices.Sorted(maps.Keys(e.Markets)) {
		total := OpenInterest{Symbol: symbol}
		for _, a := range e.Accounts {
			h := a.Holdings[symbol]
			if h == nil {
				continue
			}
			total.Long += max(h.Position.Size, 0)
			total.Short += max(-h.Position.Size, 0)
			total.PnL += h.Position.pnl(e.Markets[symbol].Mark)
		}
		totals = append(totals, total)
	}
	return totals
}
