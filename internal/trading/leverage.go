package trading

import (
	"context"
	"fmt"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// SetLeverage asks the engine to change the leverage of a user in one market.
//
// The engine makes the decision, but its answer arrives later. Checking the
// rules here too means that nearly every refusal reaches the user at once.
func (s *Service) SetLeverage(ctx context.Context, userID uuid.UUID, symbol string, leverage int64) error {
	m, err := s.market(ctx, symbol)
	if err != nil {
		return err
	}
	if leverage < 1 || leverage > m.GetMaxLeverage() {
		return ErrLeverage
	}
	a, err := s.engine.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: userID.String()})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	for _, p := range a.GetPositions() {
		if p.GetSymbol() == symbol {
			return ErrLeverageInUse
		}
	}
	for _, u := range a.GetMarkets() {
		if u.GetSymbol() == symbol && u.GetOpenOrders() > 0 {
			return ErrLeverageInUse
		}
	}
	return s.send(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_SetLeverage{
		SetLeverage: &exchangev1.SetLeverage{Symbol: symbol, Leverage: leverage},
	}})
}
