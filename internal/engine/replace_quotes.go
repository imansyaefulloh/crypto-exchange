package engine

import exchangev1 "crypto-exchange/gen/exchange/v1"

// reasonReplaced means that newer quotes took the place of an order.
const reasonReplaced = "replaced"

// replaceQuotes cancels a user's orders in one market and places new ones. As
// one command, it can't be interrupted, so others never find an empty book.
func (e *Engine) replaceQuotes(userID string, c *exchangev1.ReplaceQuotes) {
	if userID == "" || e.Markets[c.GetSymbol()] == nil || len(c.GetQuotes()) > maxOpenOrders {
		e.reject(userID, "", reasonInvalidCommand)
		return
	}
	e.cancelAll(userID, c.GetSymbol(), reasonReplaced)
	for _, q := range c.GetQuotes() {
		// A bad quote is rejected like any other order. The rest still count.
		e.place(userID, &exchangev1.PlaceOrder{
			OrderId: q.GetOrderId(), Symbol: c.GetSymbol(), Side: q.GetSide(), Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Price: q.GetPrice(), Qty: q.GetQty(),
		})
	}
}
