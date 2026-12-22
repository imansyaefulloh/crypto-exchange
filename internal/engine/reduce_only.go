package engine

import (
	"slices"

	"crypto-exchange/internal/fixed"
)

// reasonReduceOnly means that an order could only have opened or increased a
// position, although it was allowed only to shrink one.
const reasonReduceOnly = "reduce_only"

// closable returns how much an order on this side could close.
func (h *holding) closable(side Side) fixed.Qty {
	if h == nil || h.Position.side() != -side {
		return 0
	}
	return h.Position.abs()
}

// trimReduceOnly makes sure that the resting reduce-only orders of a user can't
// close more than the position. The newest orders give way first.
func (e *Engine) trimReduceOnly(userID, symbol string) {
	h := e.Accounts[userID].Holdings[symbol]
	left := h.Position.abs()
	for _, o := range slices.Clone(h.orders) { // cancel changes the list.
		if !o.ReduceOnly {
			continue
		}
		keep := min(o.Remaining, left, h.closable(o.Side))
		left -= keep
		switch cut := o.Remaining - keep; {
		case keep == 0:
			e.cancel(o, reasonReduceOnly)
		case cut > 0:
			e.Markets[symbol].own(o.Side).reduce(o, cut)
			o.Qty -= cut
			e.emitOrder(o, o.restingStatus(), reasonReduceOnly)
		}
	}
}
