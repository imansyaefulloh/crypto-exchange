package engine

import exchangev1 "crypto-exchange/gen/exchange/v1"

// setLeverage changes the leverage of a user in one market. Existing orders and
// positions were paid for with the old value, so there must not be any.
func (e *Engine) setLeverage(userID string, c *exchangev1.SetLeverage) {
	m := e.Markets[c.GetSymbol()]
	switch {
	case userID == "":
		e.reject(userID, "", reasonInvalidCommand)
		return
	case m == nil:
		e.reject(userID, "", "unknown_market")
		return
	case c.GetLeverage() < 1 || c.GetLeverage() > m.cfg.MaxLeverage:
		e.reject(userID, "", "invalid_leverage")
		return
	}
	_, h := e.holding(userID, c.GetSymbol())
	if h.Position.Size != 0 || len(h.orders) > 0 {
		e.reject(userID, "", "leverage_in_use")
		return
	}
	h.Leverage = c.GetLeverage()
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_LeverageChanged{LeverageChanged: &exchangev1.LeverageChanged{
		UserId: userID, Symbol: c.GetSymbol(), Leverage: h.Leverage,
	}}})
}
