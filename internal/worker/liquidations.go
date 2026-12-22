package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func saveLiquidation(ctx context.Context, q *db.Queries, offset int64, at time.Time, l *exchangev1.LiquidationChanged) error {
	id, err := uuid.Parse(l.GetLiquidationId())
	if err != nil {
		return fmt.Errorf("liquidation id %q: %w", l.GetLiquidationId(), err)
	}
	userID, err := uuid.Parse(l.GetUserId())
	if err != nil {
		return fmt.Errorf("user id %q: %w", l.GetUserId(), err)
	}
	if err := q.SaveLiquidation(ctx, db.SaveLiquidationParams{
		ID: id, UserID: userID, Symbol: l.GetSymbol(), Size: l.GetSize(), EntryCost: l.GetEntryCost(), Margin: l.GetMargin(), MarkPrice: l.GetMarkPrice(),
		ClosedQty: l.GetClosedQty(), ClosedValue: l.GetClosedValue(), RealizedPnl: l.GetRealizedPnl(), Insured: l.GetInsured(),
		Fee: l.GetFee(), Returned: l.GetReturned(), Finished: l.GetFinished(), CommandOffset: offset, CreatedAt: at,
	}); err != nil {
		return fmt.Errorf("save liquidation: %w", err)
	}
	return nil
}
