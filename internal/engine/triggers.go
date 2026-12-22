package engine

import (
	"cmp"
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	reasonInvalidTrigger = "invalid_trigger"
	reasonPositionClosed = "position_closed"
	reasonOtherTriggered = "other_triggered"
)

const (
	takeProfit = exchangev1.TriggerKind_TRIGGER_KIND_TAKE_PROFIT
	stopLoss   = exchangev1.TriggerKind_TRIGGER_KIND_STOP_LOSS
)

// trigger closes the whole position when the mark price reaches its price.
type trigger struct {
	ID    string      `json:"id"`
	Price fixed.Price `json:"price"`
}

// slot returns where a holding keeps this kind of trigger.
func (h *holding) slot(kind exchangev1.TriggerKind) **trigger {
	if kind == takeProfit {
		return &h.TakeProfit
	}
	return &h.StopLoss
}

// direction tells on which side of the price a trigger waits for a position:
// 1 is above, and -1 below.
func direction(kind exchangev1.TriggerKind, side Side) Side {
	if kind == takeProfit {
		return side
	}
	return -side
}

// reached tells whether the price has arrived at a trigger or gone past it.
func (t *trigger) reached(kind exchangev1.TriggerKind, side Side, mark fixed.Price) bool {
	return t != nil && int64(mark-t.Price)*int64(direction(kind, side)) >= 0
}

// validTriggers tells whether both prices are on the right side of now. Zero
// means that there is no trigger.
func (m *market) validTriggers(side Side, take, stop, now fixed.Price) bool {
	for kind, price := range map[exchangev1.TriggerKind]fixed.Price{takeProfit: take, stopLoss: stop} {
		if price < 0 || price > m.cfg.IndexPrice*maxRise {
			return false
		}
		if price != 0 && (&trigger{Price: price}).reached(kind, side, now) {
			return false
		}
	}
	return true
}

func (e *Engine) setTriggers(userID string, c *exchangev1.SetTriggers) {
	m := e.Markets[c.GetSymbol()]
	var h *holding
	if a := e.Accounts[userID]; a != nil {
		h = a.Holdings[c.GetSymbol()]
	}
	take, stop := fixed.Price(c.GetTakeProfit()), fixed.Price(c.GetStopLoss())
	reason := ""
	switch {
	case userID == "":
		reason = reasonInvalidCommand
	case m == nil:
		reason = "unknown_market"
	case h == nil || h.Position.Size == 0:
		reason = "no_position"
	case h.Closing != "" || h.Liquidation != nil:
		reason = "position_closing"
	case !m.validTriggers(h.Position.side(), take, stop, m.Mark):
		reason = reasonInvalidTrigger
	}
	if reason != "" {
		e.reject(userID, "", reason)
		return
	}
	key := positionKey{userID, c.GetSymbol()}
	e.setTrigger(key, h, takeProfit, take)
	e.setTrigger(key, h, stopLoss, stop)
}

// setTrigger replaces a trigger, or removes it when the price is zero.
func (e *Engine) setTrigger(key positionKey, h *holding, kind exchangev1.TriggerKind, price fixed.Price) {
	slot := h.slot(kind)
	switch old := *slot; {
	case old != nil && old.Price == price:
		return
	case price == 0:
		e.cancelTrigger(key, h, kind, reasonUser)
		return
	}
	e.cancelTrigger(key, h, kind, reasonReplaced)
	*slot = &trigger{ID: e.newID(), Price: price}
	e.emitTrigger(key, kind, *slot, exchangev1.TriggerStatus_TRIGGER_STATUS_ACTIVE, "")
}

func (e *Engine) cancelTrigger(key positionKey, h *holding, kind exchangev1.TriggerKind, reason string) {
	slot := h.slot(kind)
	if *slot != nil {
		e.emitTrigger(key, kind, *slot, exchangev1.TriggerStatus_TRIGGER_STATUS_CANCELLED, reason)
		*slot = nil
	}
}

// dropTriggers forgets everything that belonged to a position.
func (e *Engine) dropTriggers(key positionKey, h *holding, reason string) {
	h.Closing = ""
	e.cancelTrigger(key, h, takeProfit, reason)
	e.cancelTrigger(key, h, stopLoss, reason)
}

// fireTriggers closes the positions in one market whose triggers were reached,
// and continues with those that couldn't be closed completely before.
func (e *Engine) fireTriggers(symbol string) {
	m := e.Markets[symbol]
	var found []string
	for userID, a := range e.Accounts {
		if h := a.Holdings[symbol]; h != nil && (h.Closing != "" || h.reached(m.Mark) != 0) {
			found = append(found, userID)
		}
	}
	slices.SortFunc(found, cmp.Compare) // The order of a Go map is random.
	for _, userID := range found {
		key, h := positionKey{userID, symbol}, e.Accounts[userID].Holdings[symbol]
		// An earlier one in this list may have caused a liquidation here.
		if kind := h.reached(m.Mark); kind != 0 {
			e.emitTrigger(key, kind, *h.slot(kind), exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED, "")
			*h.slot(kind) = nil
			e.dropTriggers(key, h, reasonOtherTriggered)
			h.Closing = map[exchangev1.TriggerKind]string{takeProfit: "take_profit", stopLoss: "stop_loss"}[kind]
		}
		if h.Closing != "" {
			e.closePosition(m, key, h)
			e.liquidateUnsafe()
		}
	}
}

// reached returns the kind of trigger that the price has reached, or 0.
func (h *holding) reached(mark fixed.Price) exchangev1.TriggerKind {
	for _, kind := range []exchangev1.TriggerKind{stopLoss, takeProfit} {
		if (*h.slot(kind)).reached(kind, h.Position.side(), mark) {
			return kind
		}
	}
	return 0
}

// closePosition sends a market order for the whole position.
func (e *Engine) closePosition(m *market, key positionKey, h *holding) {
	side, reason := -h.Position.side(), h.Closing
	o := &order{
		ID: e.newID(), UserID: key.userID, Symbol: key.symbol, Side: side, Type: exchangev1.OrderType_ORDER_TYPE_MARKET,
		Price: m.bandPrice(side, priceBand), Qty: h.Position.abs(), Remaining: h.Position.abs(), ReduceOnly: true,
	}
	for e.match(m, o) == reasonSelfTrade {
		// The user's own order is in the way. Protecting the position is more
		// important.
		e.cancel(m.own(-side).best(), reasonSelfTrade)
	}
	switch o.Remaining {
	case o.Qty: // Nobody wants to trade now. The next tick tries again.
	case 0:
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_FILLED, reason)
	default:
		e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_CANCELLED, reason)
	}
}

func (e *Engine) emitTrigger(key positionKey, kind exchangev1.TriggerKind, t *trigger, status exchangev1.TriggerStatus, reason string) {
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_TriggerChanged{TriggerChanged: &exchangev1.TriggerChanged{
		TriggerId: t.ID, UserId: key.userID, Symbol: key.symbol, Kind: kind, Price: int64(t.Price), Status: status, Reason: reason,
	}}})
}
