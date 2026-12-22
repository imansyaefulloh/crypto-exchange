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

// saveFills saves both sides of a trade.
func saveFills(ctx context.Context, q *db.Queries, at time.Time, t *exchangev1.Trade) error {
	for _, f := range []struct {
		*exchangev1.Fill
		role, side string
	}{{t.GetMaker(), "maker", trading.OtherSideWord(t.GetTakerSide())}, {t.GetTaker(), "taker", trading.SideWord(t.GetTakerSide())}} {
		orderID, err := uuid.Parse(f.GetOrderId())
		if err != nil {
			return fmt.Errorf("order id %q: %w", f.GetOrderId(), err)
		}
		userID, err := uuid.Parse(f.GetUserId())
		if err != nil {
			return fmt.Errorf("user id %q: %w", f.GetUserId(), err)
		}
		if err := q.SaveFill(ctx, db.SaveFillParams{
			OrderID: orderID, UserID: userID, Symbol: t.GetSymbol(), TradeID: t.GetTradeId(), Side: f.side, Role: f.role,
			Price: t.GetPrice(), Qty: t.GetQty(), Fee: f.GetFee(), RealizedPnl: f.GetRealizedPnl(), CreatedAt: at,
		}); err != nil {
			return fmt.Errorf("save fill: %w", err)
		}
	}
	return nil
}

// saveTrade saves the public part of a trade. Candles are made from these rows.
func saveTrade(ctx context.Context, q *db.Queries, at time.Time, t *exchangev1.Trade) error {
	if err := q.SaveTrade(ctx, db.SaveTradeParams{
		Symbol: t.GetSymbol(), TradeID: t.GetTradeId(), Price: t.GetPrice(), Qty: t.GetQty(),
		TakerSide: trading.SideWord(t.GetTakerSide()), CreatedAt: at,
	}); err != nil {
		return fmt.Errorf("save trade: %w", err)
	}
	return nil
}
