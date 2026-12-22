package engine

// validOrderTriggers checks the triggers of a new order. A limit order is
// compared with its own price, because that is where its position will start.
func validOrderTriggers(m *market, o *order) bool {
	if o.TakeProfit == 0 && o.StopLoss == 0 {
		return true
	}
	start := m.Mark
	if !o.isMarket() {
		start = o.Price
	}
	return !o.ReduceOnly && m.validTriggers(o.Side, o.TakeProfit, o.StopLoss, start)
}

// startTriggers gives the triggers of an order to the position that it has just
// opened or increased. A kind that the order doesn't have stays as it is.
func (e *Engine) startTriggers(h *holding, o *order) {
	// The user may have changed them since the first fill. And a position that is
	// being closed needs no new ones.
	if o.TriggersStarted || h.Closing != "" {
		return
	}
	o.TriggersStarted = true
	key := positionKey{o.UserID, o.Symbol}
	if o.TakeProfit != 0 {
		e.setTrigger(key, h, takeProfit, o.TakeProfit)
	}
	if o.StopLoss != 0 {
		e.setTrigger(key, h, stopLoss, o.StopLoss)
	}
}
