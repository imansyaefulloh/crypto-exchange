package engine

import "crypto-exchange/internal/fixed"

// reserveFor returns the money that an order must hold: its margin and the
// highest fee it could pay. price is the worst price at which it can fill.
func reserveFor(m *Market, price fixed.Price, qty fixed.Qty, leverage int64) fixed.USDT {
	value := notional(price, qty)
	return fixed.USDT(mulCeil(int64(value), 1, leverage)) + fee(value, m.TakerFee)
}

// reservePrice returns the worst price for the user at which an order can fill.
// A sell order can also fill above its limit, at the best bid, and then needs
// more margin.
func reservePrice(m *market, side Side, limit fixed.Price) fixed.Price {
	if side == Buy {
		return limit
	}
	return max(limit, m.bids.bestPrice())
}

// insuranceSeed is the money that the insurance fund starts with.
const insuranceSeed = 1_000_000 * fixed.USDTScale

// setReserve changes how much money an order holds.
func (e *Engine) setReserve(a *account, o *order, reserve fixed.USDT) {
	change := reserve - o.Reserved
	o.Reserved = reserve
	a.InOrders += change
	a.Available -= change
}
