package engine

import (
	"maps"
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

const (
	reasonNotFound = "order_not_found"
	// reasonUser means that the user asked for the cancellation.
	reasonUser = "cancelled_by_user"
)

func (e *Engine) cancelOne(userID, orderID string) {
	o := e.Orders[orderID]
	// The answer is the same for an order of somebody else, so nobody can find
	// out which ids exist.
	if o == nil || o.UserID != userID {
		e.reject(userID, orderID, reasonNotFound)
		return
	}
	e.cancel(o, reasonUser)
}

// cancelAll cancels the user's orders in one market, or in all of them.
func (e *Engine) cancelAll(userID, symbol, reason string) {
	a := e.Accounts[userID]
	if a == nil {
		return
	}
	// The order of a Go map is random. Sorting keeps every run the same.
	for _, s := range slices.Sorted(maps.Keys(a.Holdings)) {
		if symbol != "" && symbol != s {
			continue
		}
		for _, o := range slices.Clone(a.Holdings[s].orders) {
			e.cancel(o, reason)
		}
	}
}

// cancel removes an order from the book and gives back its money.
func (e *Engine) cancel(o *order, reason string) {
	e.unrest(o)
	e.setReserve(e.Accounts[o.UserID], o, 0)
	e.emitOrder(o, exchangev1.OrderStatus_ORDER_STATUS_CANCELLED, reason)
	e.touch(o.UserID)
}

// unrest is the opposite of rest.
func (e *Engine) unrest(o *order) {
	e.Markets[o.Symbol].own(o.Side).remove(o)
	h := e.Accounts[o.UserID].Holdings[o.Symbol]
	i := slices.Index(h.orders, o)
	h.orders = slices.Delete(h.orders, i, i+1)
	delete(e.Orders, o.ID)
}
