package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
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
		ID: id, UserID: userID, Symbol: o.GetSymbol(), Side: trading.SideWord(o.GetSide()), Type: trading.TypeWord(o.GetType()),
		Price: o.GetPrice(), Qty: o.GetQty(), Filled: o.GetFilled(), Status: trading.StatusWord(o.GetStatus()), Reason: o.GetReason(),
		CommandOffset: offset, ReduceOnly: o.GetReduceOnly(), TakeProfit: o.GetTakeProfit(), StopLoss: o.GetStopLoss(), At: at,
	})
	if err != nil {
		return fmt.Errorf("save order: %w", err)
	}
	return nil
}
