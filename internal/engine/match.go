package engine

import (
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const reasonSelfTrade = "self_trade"

// match fills an incoming order with resting ones: the best price first, then
// the oldest. The resting order sets the price. It returns why it had to stop
// early, or "".
func (e *Engine) match(m *market, taker *order) (stopped string) {
	others := m.own(-taker.Side)
	for taker.Remaining > 0 {
		maker := others.best()
		if maker == nil || int64(maker.Price-taker.Price)*int64(taker.Side) > 0 {
			return ""
		}
		if maker.UserID == taker.UserID {
			return reasonSelfTrade
		}
		e.trade(m, maker, taker, min(maker.Remaining, taker.Remaining))
	}
	return ""
}

func (e *Engine) trade(m *market, maker, taker *order, qty fixed.Qty) {
	price := maker.Price
	m.own(maker.Side).reduce(maker, qty)
	taker.Remaining -= qty
	makerStatus := exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED
	if maker.Remaining == 0 {
		e.unrest(maker)
		makerStatus = exchangev1.OrderStatus_ORDER_STATUS_FILLED
	}

	m.Trades++
	m.Last = price
	money := &posting{}
	event := &exchangev1.Trade{
		Symbol: maker.Symbol, TradeId: m.Trades, Price: int64(price), Qty: int64(qty), TakerSide: taker.Side.proto(),
		Maker: e.fill(m, money, maker, price, qty, m.cfg.MakerFee),
		Taker: e.fill(m, money, taker, price, qty, m.cfg.TakerFee),
	}
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_Trade{Trade: event}})
	e.post("trade", money)
	e.emitOrder(maker, makerStatus, "")
	e.trimReduceOnly(maker.UserID, maker.Symbol)
	e.trimReduceOnly(taker.UserID, taker.Symbol)
}

// fill changes the position and the money of one user. The order's Remaining is
// already smaller.
func (e *Engine) fill(m *market, money *posting, o *order, price fixed.Price, qty fixed.Qty, rate fixed.PPM) *exchangev1.Fill {
	a, h := e.holding(o.UserID, o.Symbol)
	f := &exchangev1.Fill{OrderId: o.ID, UserId: o.UserID}

	// This part of the order no longer needs its reserve.
	held := o.Reserved
	var keep fixed.USDT
	if o.Remaining > 0 && held > 0 {
		keep = reserveFor(m.cfg, o.ReservePrice, o.Remaining, h.Leverage)
	}
	e.setReserve(a, o, keep)
	freed := held - keep

	// An order against the position first makes it smaller. If anything is left
	// after that, it opens a position on the other side.
	var closing fixed.Qty
	if int64(h.Position.Size)*int64(o.Side) < 0 {
		closing = min(qty, h.Position.abs())
	}
	switch {
	case h.Liquidation != nil:
		f.RealizedPnl = int64(e.reduceByForce(money, h, o, price, closing))
	case closing > 0:
		pnl, paid := e.reducePosition(money, a, h, o, price, closing, rate)
		f.RealizedPnl, f.Fee = int64(pnl), int64(paid)
	}
	if closing > 0 && h.Position.Size == 0 {
		e.dropTriggers(positionKey{o.UserID, o.Symbol}, h, reasonPositionClosed)
	}
	if opening := qty - closing; opening > 0 {
		f.Fee += int64(e.increasePosition(money, a, h, o, price, opening, rate, freed))
		e.startTriggers(h, o)
	}
	e.touch(o.UserID)
	e.movePosition(o.UserID, o.Symbol)
	e.unchecked = append(e.unchecked, positionKey{o.UserID, o.Symbol})
	return f
}
