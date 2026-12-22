package engine

import (
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// Repeating an order id within this time does nothing. The API repeats an order
// for up to ten minutes. A few more leave room for delays.
const orderMemoryMS = 15 * 60 * 1000

func (e *Engine) place(userID string, p *exchangev1.PlaceOrder) {
	if userID == "" || p.GetOrderId() == "" {
		e.reject(userID, p.GetOrderId(), reasonInvalidCommand)
		return
	}
	if !e.OrderIDs.add(p.GetOrderId(), e.Now, e.Now+orderMemoryMS) {
		return
	}
	o := &order{
		ID: p.GetOrderId(), UserID: userID, Symbol: p.GetSymbol(), Side: sideOf(p.GetSide()), Type: p.GetType(),
		Price: fixed.Price(p.GetPrice()), Qty: fixed.Qty(p.GetQty()), Remaining: fixed.Qty(p.GetQty()), Seq: e.LastCommand,
	}
	m := e.Markets[o.Symbol]
	if reason := e.checkOrder(m, o); reason != "" {
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_REJECTED, reason)
		return
	}

	a, h := e.holding(userID, o.Symbol)
	o.ReservePrice = reservePrice(m, o.Side, o.Price)
	reserve := reserveFor(m.cfg, o.ReservePrice, o.Qty, h.Leverage)
	if reserve > a.Available {
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_REJECTED, reasonInsufficientMargin)
		return
	}
	e.setReserve(a, o, reserve)
	e.touch(userID)

	switch stopped := e.match(m, o); {
	case o.Remaining == 0:
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_FILLED, "")
	case stopped != "":
		e.setReserve(a, o, 0)
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_CANCELLED, stopped)
	default:
		// From now on, others come to this order, so it fills at its own price.
		o.ReservePrice = o.Price
		e.setReserve(a, o, reserveFor(m.cfg, o.ReservePrice, o.Remaining, h.Leverage))
		e.rest(m, h, o)
		e.emitOrder(o, o.restingStatus(), "")
	}
}

func (o *order) restingStatus() exchangev1.OrderStatus {
	if o.Remaining < o.Qty {
		return exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED
	}
	return exchangev1.OrderStatus_ORDER_STATUS_OPEN
}

// checkOrder returns why an order is not allowed, or "". It changes nothing.
func (e *Engine) checkOrder(m *market, o *order) string {
	switch {
	case m == nil:
		return "unknown_market"
	case o.Side == 0 || o.Type != exchangev1.OrderType_ORDER_TYPE_LIMIT:
		return reasonInvalidCommand
	case o.Qty <= 0 || o.Qty > m.cfg.MaxQty:
		return "invalid_quantity"
	case o.Price <= 0:
		return "invalid_price"
	case int64(max(o.Price-m.Mark, m.Mark-o.Price)) > mulFloor(int64(m.Mark), int64(farLimit), fixed.PPMScale):
		return "price_too_far"
	case int64(o.Price-m.bandPrice(o.Side))*int64(o.Side) > 0:
		return "price_band"
	}
	if a := e.Accounts[o.UserID]; a != nil && a.Holdings[o.Symbol] != nil && len(a.Holdings[o.Symbol].orders) >= maxOpenOrders {
		return "too_many_orders"
	}
	return ""
}

// rest puts an order into the book, where it waits for others.
func (e *Engine) rest(m *market, h *holding, o *order) {
	m.own(o.Side).add(o)
	h.orders = append(h.orders, o)
	e.Orders[o.ID] = o
}

// holding returns the part of an account that belongs to one market, and
// creates it when the user is new there.
func (e *Engine) holding(userID, symbol string) (*account, *holding) {
	a := e.Accounts[userID]
	if a == nil {
		a = &account{}
		e.Accounts[userID] = a
	}
	h := a.Holdings[symbol]
	if h == nil {
		h = &holding{Leverage: e.Markets[symbol].cfg.DefaultLeverage}
		if a.Holdings == nil {
			a.Holdings = map[string]*holding{}
		}
		a.Holdings[symbol] = h
	}
	return a, h
}

func sideOf(s exchangev1.Side) Side {
	switch s {
	case exchangev1.Side_SIDE_BUY:
		return Buy
	case exchangev1.Side_SIDE_SELL:
		return Sell
	}
	return 0
}

// proto returns the side as it is written in messages.
func (s Side) proto() exchangev1.Side {
	switch s {
	case Buy:
		return exchangev1.Side_SIDE_BUY
	case Sell:
		return exchangev1.Side_SIDE_SELL
	}
	return exchangev1.Side_SIDE_UNSPECIFIED
}

func (e *Engine) emitOrder(o *order, status exchangev1.OrderStatus, reason string) {
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_OrderChanged{OrderChanged: &exchangev1.OrderChanged{
		OrderId: o.ID, UserId: o.UserID, Symbol: o.Symbol, Side: o.Side.proto(), Type: o.Type,
		Price: int64(o.Price), Qty: int64(o.Qty), Filled: int64(o.Qty - o.Remaining), Status: status, Reason: reason,
	}}})
}
