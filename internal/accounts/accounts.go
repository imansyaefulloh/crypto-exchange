package accounts

import (
	"context"
	"fmt"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// Balance is the money of a user, and the positions that hold the rest of it.
type Balance struct {
	Available fixed.USDT
	InOrders  fixed.USDT
	Positions []*exchangev1.Position
	Markets   []*exchangev1.MarketUse
}

// Balance asks the engine, because the database is always slightly behind.
func (s *Service) Balance(ctx context.Context, userID uuid.UUID) (Balance, error) {
	a, err := s.engine.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: userID.String()})
	if err != nil {
		return Balance{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return Balance{Available: fixed.USDT(a.GetAvailable()), InOrders: fixed.USDT(a.GetInOrders()), Positions: a.GetPositions(), Markets: a.GetMarkets()}, nil
}

// PageSize is the number of rows in one page of history.
const PageSize = 50

// Ledger returns a page of the user's money movements, newest first. It
// contains the entries older than the entry called before.
//
// Page numbers wouldn't work here: every new entry would push old ones to the
// next page, and the reader would see them twice.
func (s *Service) Ledger(ctx context.Context, userID uuid.UUID, before int64) ([]db.ListLedgerEntriesRow, error) {
	rows, err := db.New(s.db).ListLedgerEntries(ctx, db.ListLedgerEntriesParams{
		Accounts: []string{"user:" + userID.String() + ":wallet"}, Before: before, PageSize: PageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("list ledger entries: %w", err)
	}
	return rows, nil
}

// Deposits returns a page of the user's deposits, newest first.
func (s *Service) Deposits(ctx context.Context, userID, before uuid.UUID) ([]db.Deposit, error) {
	rows, err := db.New(s.db).ListDeposits(ctx, db.ListDepositsParams{UserID: userID, Before: before, PageSize: PageSize})
	if err != nil {
		return nil, fmt.Errorf("list deposits: %w", err)
	}
	return rows, nil
}
