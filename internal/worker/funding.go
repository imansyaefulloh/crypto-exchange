package worker

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func saveFundingRate(ctx context.Context, q *db.Queries, at time.Time, f *exchangev1.FundingSettled) error {
	if err := q.SaveFundingRate(ctx, db.SaveFundingRateParams{
		Symbol: f.GetSymbol(), SettledAt: at, Rate: f.GetRate(), MarkPrice: f.GetMarkPrice(),
	}); err != nil {
		return fmt.Errorf("save funding rate: %w", err)
	}
	return nil
}

func saveFundingPayment(ctx context.Context, q *db.Queries, at time.Time, p *exchangev1.FundingPaid) error {
	userID, err := uuid.Parse(p.GetUserId())
	if err != nil {
		return fmt.Errorf("user id %q: %w", p.GetUserId(), err)
	}
	if err := q.SaveFundingPayment(ctx, db.SaveFundingPaymentParams{
		UserID: userID, Symbol: p.GetSymbol(), Amount: p.GetAmount(), Size: p.GetSize(), Rate: p.GetRate(), MarkPrice: p.GetMarkPrice(), CreatedAt: at,
	}); err != nil {
		return fmt.Errorf("save funding payment: %w", err)
	}
	return nil
}
