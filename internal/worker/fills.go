package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// saveFills saves both sides of a trade.
func saveFills(ctx context.Context, q *db.Queries, at time.Time, t *exchangev1.Trade) error {
	makerSide := exchangev1.Side_SIDE_BUY
	if t.GetTakerSide() == makerSide {
		makerSide = exchangev1.Side_SIDE_SELL
	}
	for _, f := range []struct {
		*exchangev1.Fill
		role string
		side exchangev1.Side
	}{{t.GetMaker(), "maker", makerSide}, {t.GetTaker(), "taker", t.GetTakerSide()}} {
		orderID, err := uuid.Parse(f.GetOrderId())
		if err != nil {
			return fmt.Errorf("order id %q: %w", f.GetOrderId(), err)
		}
		userID, err := uuid.Parse(f.GetUserId())
		if err != nil {
			return fmt.Errorf("user id %q: %w", f.GetUserId(), err)
		}
		if err := q.SaveFill(ctx, db.SaveFillParams{
			OrderID: orderID, UserID: userID, Symbol: t.GetSymbol(), TradeID: t.GetTradeId(), Side: sides[f.side], Role: f.role,
			Price: t.GetPrice(), Qty: t.GetQty(), Fee: f.GetFee(), RealizedPnl: f.GetRealizedPnl(), CreatedAt: at,
		}); err != nil {
			return fmt.Errorf("save fill: %w", err)
		}
	}
	return nil
}
