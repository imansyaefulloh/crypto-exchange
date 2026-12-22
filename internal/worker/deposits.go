package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
)

// finishDeposit saves the engine's answer. It changes nothing for an id that
// isn't a deposit, such as that of a rejected order.
func finishDeposit(ctx context.Context, q *db.Queries, depositID, status string, at time.Time) error {
	id, err := uuid.Parse(depositID)
	if err != nil {
		return nil // Our API never sends such an id, so there is no row for it.
	}
	if err := q.FinishDeposit(ctx, db.FinishDepositParams{ID: id, Status: status, At: &at}); err != nil {
		return fmt.Errorf("finish deposit: %w", err)
	}
	return nil
}
