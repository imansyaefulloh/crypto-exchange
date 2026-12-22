package trading

import (
	"context"
	"fmt"
	"uuid"

	"crypto-exchange/gen/db"
)

// PageSize is the number of rows in one page of history.
const PageSize = 50

// OrderFilter chooses which orders to list. Empty fields mean everything.
type OrderFilter struct {
	Symbol   string
	OpenOnly bool
	// Before is the id of the last order that the reader already has.
	Before uuid.UUID
}

// Orders returns a page of the user's orders, newest first.
func (s *Service) Orders(ctx context.Context, userID uuid.UUID, f OrderFilter) ([]db.Order, error) {
	q := db.New(s.db)
	var orders []db.Order
	var err error
	if f.OpenOnly {
		orders, err = q.ListOpenOrders(ctx, db.ListOpenOrdersParams{UserID: userID, Symbol: f.Symbol, Before: f.Before, PageSize: PageSize})
	} else {
		orders, err = q.ListOrders(ctx, db.ListOrdersParams{UserID: userID, Symbol: f.Symbol, Before: f.Before, PageSize: PageSize})
	}
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

// Triggers returns a page of the user's take-profits and stop-losses, newest
// first.
func (s *Service) Triggers(ctx context.Context, userID uuid.UUID, symbol string, before uuid.UUID) ([]db.Trigger, error) {
	rows, err := db.New(s.db).ListTriggers(ctx, db.ListTriggersParams{UserID: userID, Symbol: symbol, Before: before, PageSize: PageSize})
	if err != nil {
		return nil, fmt.Errorf("list triggers: %w", err)
	}
	return rows, nil
}

// Liquidations returns a page of the user's liquidations, newest first.
func (s *Service) Liquidations(ctx context.Context, userID uuid.UUID, symbol string, before uuid.UUID) ([]db.Liquidation, error) {
	rows, err := db.New(s.db).ListLiquidations(ctx, db.ListLiquidationsParams{UserID: userID, Symbol: symbol, Before: before, PageSize: PageSize})
	if err != nil {
		return nil, fmt.Errorf("list liquidations: %w", err)
	}
	return rows, nil
}

// Fills returns a page of the user's fills, newest first: those older than the
// fill called before.
func (s *Service) Fills(ctx context.Context, userID uuid.UUID, symbol string, before int64) ([]db.Fill, error) {
	fills, err := db.New(s.db).ListFills(ctx, db.ListFillsParams{UserID: userID, Symbol: symbol, Before: before, PageSize: PageSize})
	if err != nil {
		return nil, fmt.Errorf("list fills: %w", err)
	}
	return fills, nil
}
