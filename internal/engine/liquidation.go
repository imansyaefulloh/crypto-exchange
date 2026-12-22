package engine

import (
	"cmp"
	"fmt"
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	// reasonLiquidating refuses orders while a position is closed by force.
	reasonLiquidating = "liquidation_in_progress"
	// reasonLiquidation marks everything that a liquidation does.
	reasonLiquidation = "liquidation"
	// liquidationBand is how far beyond the mark price the position may be sold.
	liquidationBand fixed.PPM = 50_000 // 5%
)

// liquidation closes a position before it loses more than its margin. If too
// few people want to trade, it takes several ticks.
type liquidation struct {
	ID string `json:"id"`
	// Tried is the last command in which we tried to close the position.
	Tried int64 `json:"tried"`
	// Start is the position before the liquidation, and Mark its price.
	Start position    `json:"start"`
	Mark  fixed.Price `json:"mark"`
	// These add up over all steps.
	Value   fixed.USDT `json:"value"`
	PnL     fixed.USDT `json:"pnl"`
	Insured fixed.USDT `json:"insured"`
}

// unsafe tells whether the remaining money of a position is too little.
func (p position) unsafe(m *market) bool {
	needed := mulCeil(int64(notional(m.Mark, p.abs())), int64(m.cfg.Maintenance), fixed.PPMScale)
	return p.Size != 0 && int64(p.Margin+p.pnl(m.Mark)) <= needed
}

// checkPositions remembers the positions of a market that must be closed.
func (e *Engine) checkPositions(symbol string) {
	var found []positionKey
	for userID, a := range e.Accounts {
		if h := a.Holdings[symbol]; h != nil && (h.Liquidation != nil || h.Position.unsafe(e.Markets[symbol])) {
			found = append(found, positionKey{userID, symbol})
		}
	}
	// The order of a Go map is random. Sorting keeps every run the same.
	slices.SortFunc(found, func(a, b positionKey) int { return cmp.Compare(a.userID, b.userID) })
	e.unchecked = append(e.unchecked, found...)
}

// liquidateUnsafe closes unsafe positions. Whoever takes one over can become
// unsafe as well, so the list can grow while we work on it. It ends, because
// every position gets only one try per command.
func (e *Engine) liquidateUnsafe() {
	for i := 0; i < len(e.unchecked); i++ {
		key := e.unchecked[i]
		m, h := e.Markets[key.symbol], e.Accounts[key.userID].Holdings[key.symbol]
		if h.Liquidation == nil {
			if !h.Position.unsafe(m) {
				continue
			}
			e.cancelAll(key.userID, key.symbol, reasonLiquidation)
			e.dropTriggers(key, h, reasonLiquidation)
			h.Liquidation = &liquidation{ID: e.newID(), Tried: -1, Start: h.Position, Mark: m.Mark}
			e.emitLiquidation(key, h, 0, 0)
		}
		if h.Liquidation.Tried < e.LastCommand {
			h.Liquidation.Tried = e.LastCommand
			e.liquidate(m, key, h)
		}
	}
	e.unchecked = nil
}

// liquidate tries to close a position with one order, which never waits in the
// book.
func (e *Engine) liquidate(m *market, key positionKey, h *holding) {
	l, side := h.Liquidation, -h.Position.side()
	o := &order{
		ID: l.ID, UserID: key.userID, Symbol: key.symbol, Side: side, Type: exchangev1.OrderType_ORDER_TYPE_MARKET,
		Price: m.bandPrice(side, liquidationBand), Qty: l.Start.abs(), Remaining: h.Position.abs(), ReduceOnly: true,
	}
	before := o.Remaining
	// This can't meet an own order, because all of them are cancelled.
	e.match(m, o)
	if o.Remaining == before {
		return
	}
	if o.Remaining > 0 {
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED, reasonLiquidation)
		e.emitLiquidation(key, h, 0, 0)
		return
	}
	e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_FILLED, reasonLiquidation)

	// The fee comes last, and only from what is left.
	left := h.Position.Margin
	paid := min(fee(l.Value, m.cfg.LiquidationFee), left)
	h.Position.Margin = 0
	e.Accounts[key.userID].Available += left - paid
	money := &posting{}
	money.add(ledgerMargin(key.userID, key.symbol), -left)
	money.add(ledgerInsurance, paid)
	money.add(ledgerWallet(key.userID), left-paid)
	e.post(reasonLiquidation, money)
	e.emitLiquidation(key, h, paid, left-paid)
	h.Liquidation = nil
}

// reduceByForce closes a part of a position during its liquidation. Until the
// end, the margin stays where it is, because a later part can lose more.
func (e *Engine) reduceByForce(money *posting, h *holding, o *order, price fixed.Price, qty fixed.Qty) (pnl fixed.USDT) {
	l, p := h.Liquidation, &h.Position
	pnl = p.shrink(price, qty)
	insured := max(0, -(p.Margin + pnl))
	p.Margin += pnl + insured
	l.Value += notional(price, qty)
	l.PnL += pnl
	l.Insured += insured

	money.add(ledgerMargin(o.UserID, o.Symbol), pnl+insured)
	money.add(ledgerClearing, -pnl)
	money.add(ledgerInsurance, -insured)
	return pnl
}

func (e *Engine) emitLiquidation(key positionKey, h *holding, paid, returned fixed.USDT) {
	l := h.Liquidation
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_LiquidationChanged{LiquidationChanged: &exchangev1.LiquidationChanged{
		LiquidationId: l.ID, UserId: key.userID, Symbol: key.symbol,
		Size: int64(l.Start.Size), EntryCost: int64(l.Start.EntryCost), Margin: int64(l.Start.Margin), MarkPrice: int64(l.Mark),
		ClosedQty: int64(l.Start.abs() - h.Position.abs()), ClosedValue: int64(l.Value), RealizedPnl: int64(l.PnL), Insured: int64(l.Insured),
		Fee: int64(paid), Returned: int64(returned), Finished: h.Position.Size == 0,
	}}})
}

// newID returns an id for something that no user has asked for. Like other
// ids, it is a UUID that starts with the time, so that newer ones come later.
// The rest must be random in such an id, but here it is a counter.
func (e *Engine) newID() string {
	e.OwnIDs++
	return fmt.Sprintf("%08x-%04x-7000-8000-%012x", e.Now>>16, e.Now&0xffff, e.OwnIDs)
}
