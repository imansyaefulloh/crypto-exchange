// Package ledger keeps the permanent record of every movement of money.
package ledger

import (
	"context"
	"fmt"
	"time"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// Record saves one movement. The command offset and event index say which
// event caused it. The database refuses to save the same event twice, and
// refuses to commit entries that don't add up to zero.
func Record(ctx context.Context, q *db.Queries, offset int64, eventIndex int32, at time.Time, m *exchangev1.MoneyMoved) error {
	p := db.RecordTransactionParams{
		CommandOffset: offset, EventIndex: eventIndex, Reason: m.GetReason(), CreatedAt: at,
		Accounts: make([]string, 0, len(m.GetEntries())), Amounts: make([]int64, 0, len(m.GetEntries())),
	}
	for _, e := range m.GetEntries() {
		p.Accounts = append(p.Accounts, e.GetAccount())
		p.Amounts = append(p.Amounts, e.GetAmount())
	}
	if err := q.RecordTransaction(ctx, p); err != nil {
		return fmt.Errorf("record ledger transaction: %w", err)
	}
	return nil
}
