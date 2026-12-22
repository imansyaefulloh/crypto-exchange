package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// The database uses short words, which are easier to read than numbers.
var (
	sides    = map[exchangev1.Side]string{exchangev1.Side_SIDE_BUY: "buy", exchangev1.Side_SIDE_SELL: "sell"}
	types    = map[exchangev1.OrderType]string{exchangev1.OrderType_ORDER_TYPE_LIMIT: "limit", exchangev1.OrderType_ORDER_TYPE_MARKET: "market"}
	statuses = map[exchangev1.OrderStatus]string{
		exchangev1.OrderStatus_ORDER_STATUS_OPEN:             "open",
		exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED: "partially_filled",
		exchangev1.OrderStatus_ORDER_STATUS_FILLED:           "filled",
		exchangev1.OrderStatus_ORDER_STATUS_CANCELLED:        "cancelled",
		exchangev1.OrderStatus_ORDER_STATUS_REJECTED:         "rejected",
	}
)

func saveOrder(ctx context.Context, q *db.Queries, offset int64, at time.Time, o *exchangev1.OrderChanged) error {
	id, err := uuid.Parse(o.GetOrderId())
	if err != nil {
		return fmt.Errorf("order id %q: %w", o.GetOrderId(), err)
	}
	userID, err := uuid.Parse(o.GetUserId())
	if err != nil {
		return fmt.Errorf("user id %q: %w", o.GetUserId(), err)
	}
	err = q.SaveOrder(ctx, db.SaveOrderParams{
		ID: id, UserID: userID, Symbol: o.GetSymbol(), Side: sides[o.GetSide()], Type: types[o.GetType()],
		Price: o.GetPrice(), Qty: o.GetQty(), Filled: o.GetFilled(), Status: statuses[o.GetStatus()], Reason: o.GetReason(),
		CommandOffset: offset, ReduceOnly: o.GetReduceOnly(), At: at,
	})
	if err != nil {
		return fmt.Errorf("save order: %w", err)
	}
	return nil
}
