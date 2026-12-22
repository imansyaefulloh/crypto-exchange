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

func saveTrigger(ctx context.Context, q *db.Queries, offset int64, at time.Time, t *exchangev1.TriggerChanged) error {
	id, err := uuid.Parse(t.GetTriggerId())
	if err != nil {
		return fmt.Errorf("trigger id %q: %w", t.GetTriggerId(), err)
	}
	userID, err := uuid.Parse(t.GetUserId())
	if err != nil {
		return fmt.Errorf("user id %q: %w", t.GetUserId(), err)
	}
	if err := q.SaveTrigger(ctx, db.SaveTriggerParams{
		ID: id, UserID: userID, Symbol: t.GetSymbol(), Kind: trading.TriggerKindWord(t.GetKind()), Price: t.GetPrice(),
		Status: trading.TriggerStatusWord(t.GetStatus()), Reason: t.GetReason(), CommandOffset: offset, At: at,
	}); err != nil {
		return fmt.Errorf("save trigger: %w", err)
	}
	return nil
}
