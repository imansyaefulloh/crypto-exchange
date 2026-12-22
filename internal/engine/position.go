package engine

import (
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// position is a bet on the price of one market. It stores the total cost and
// not an average price, because an average can't be exact.
type position struct {
	// Size is positive for a long position and negative for a short one.
	Size fixed.Qty `json:"size"`
	// EntryCost is the value of the position when it was opened.
	EntryCost fixed.USDT `json:"entry_cost"`
	// Margin is the most that the user can lose.
	Margin fixed.USDT `json:"margin"`
}

func (p position) abs() fixed.Qty { return max(p.Size, -p.Size) }

func (p position) side() Side {
	switch {
	case p.Size > 0:
		return Buy
	case p.Size < 0:
		return Sell
	}
	return 0
}

// increasePosition opens a position or adds to it. freed is the reserve of this
// part of the order. It returns the fee.
func (e *Engine) increasePosition(money *posting, a *account, h *holding, o *order, price fixed.Price, qty fixed.Qty, rate fixed.PPM, freed fixed.USDT) fixed.USDT {
	value := notional(price, qty)
	paid := fee(value, rate)
	// Every fill rounds up, but the reserve was rounded up only once. When an
	// order fills in several parts, its last part could therefore lack a
	// millionth of a USDT. The margin is then that much smaller.
	margin := min(fixed.USDT(mulCeil(int64(value), 1, h.Leverage)), freed-paid)

	h.Position.Size += qty * fixed.Qty(o.Side)
	h.Position.EntryCost += value
	h.Position.Margin += margin
	a.Available -= margin + paid

	money.add(ledgerWallet(o.UserID), -margin-paid)
	money.add(ledgerMargin(o.UserID, o.Symbol), margin)
	money.add(ledgerFees, paid)
	return paid
}

// reducePosition closes a part of a position, or all of it, and pays out what
// belongs to it. It returns the profit or loss, and the fee.
//
// A loss is taken from the margin of the closed part first, then from the rest
// of the position's margin, and then from the insurance fund. It never touches
// the user's other money. That is what "isolated margin" means.
func (e *Engine) reducePosition(money *posting, a *account, h *holding, o *order, price fixed.Price, qty fixed.Qty, rate fixed.PPM) (pnl, paid fixed.USDT) {
	p := &h.Position
	margin := fixed.USDT(mulFloor(int64(p.Margin), int64(qty), int64(p.abs())))
	pnl = p.shrink(price, qty)
	p.Margin -= margin

	proceeds := margin + pnl
	var extra, insured fixed.USDT
	if proceeds < 0 {
		extra = min(-proceeds, p.Margin)
		insured = -proceeds - extra
		proceeds = 0
		p.Margin -= extra
	}
	// The fee comes last, and only from what is left.
	paid = min(fee(notional(price, qty), rate), proceeds)
	a.Available += proceeds - paid

	money.add(ledgerMargin(o.UserID, o.Symbol), -margin-extra)
	money.add(ledgerClearing, -pnl)
	money.add(ledgerInsurance, -insured)
	money.add(ledgerFees, paid)
	money.add(ledgerWallet(o.UserID), proceeds-paid)
	return pnl, paid
}

// shrink closes a part of the position at this price and returns the profit or
// loss. The margin stays the same.
func (p *position) shrink(price fixed.Price, qty fixed.Qty) fixed.USDT {
	side := p.side()
	cost := fixed.USDT(mulFloor(int64(p.EntryCost), int64(qty), int64(p.abs())))
	p.Size -= qty * fixed.Qty(side)
	p.EntryCost -= cost
	return (notional(price, qty) - cost) * fixed.USDT(side)
}

type positionKey struct{ userID, symbol string }

// movePosition makes sure that the current command ends with the new position.
func (e *Engine) movePosition(userID, symbol string) {
	if key := (positionKey{userID, symbol}); !slices.Contains(e.moved, key) {
		e.moved = append(e.moved, key)
	}
}

func (e *Engine) emitPosition(key positionKey) {
	p := e.Accounts[key.userID].Holdings[key.symbol].Position
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_PositionChanged{PositionChanged: &exchangev1.PositionChanged{
		UserId: key.userID, Symbol: key.symbol, Size: int64(p.Size), EntryCost: int64(p.EntryCost), Margin: int64(p.Margin),
	}}})
}
