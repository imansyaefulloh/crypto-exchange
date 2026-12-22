package trading

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

var (
	// ErrTrigger means that a take-profit or stop-loss is on the wrong side of
	// the price, or isn't a price at all.
	ErrTrigger = errors.New("invalid trigger")
	// ErrNoPosition means that the user has no position in this market.
	ErrNoPosition = errors.New("no position")
	// ErrClosing means that a position is already being closed.
	ErrClosing = errors.New("position is closing")
)

// SetTriggers replaces the take-profit and the stop-loss of a position. An
// empty price removes one. Like SetLeverage, it checks the rules here too, so
// that a refusal reaches the user at once.
func (s *Service) SetTriggers(ctx context.Context, userID uuid.UUID, symbol, takeProfit, stopLoss string) error {
	m, err := s.market(ctx, symbol)
	if err != nil {
		return err
	}
	take, stop, err := parseTriggers(m, takeProfit, stopLoss)
	if err != nil {
		return err
	}
	a, err := s.engine.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: userID.String()})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	for _, p := range a.GetPositions() {
		switch {
		case p.GetSymbol() != symbol:
			continue
		case p.GetClosing():
			return ErrClosing
		case !triggersFit(p.GetSize() > 0, take, stop, p.GetMarkPrice()):
			return ErrTrigger
		}
		return s.send(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_SetTriggers{
			SetTriggers: &exchangev1.SetTriggers{Symbol: symbol, TakeProfit: take, StopLoss: stop},
		}})
	}
	return ErrNoPosition
}

// parseTriggers turns both prices into ticks. Empty ones become zero.
func parseTriggers(m *exchangev1.Market, takeProfit, stopLoss string) (take, stop int64, err error) {
	parse := func(text string) int64 {
		if text == "" || err != nil {
			return 0
		}
		price, parseErr := fixed.Parse(text, int(m.GetPriceDecimals()))
		if parseErr != nil || price == 0 {
			err = ErrPrice
		}
		return price
	}
	take, stop = parse(takeProfit), parse(stopLoss)
	return take, stop, err
}

// triggersFit tells whether both are on the right side of the price. Zero means
// that there is none.
func triggersFit(long bool, take, stop, price int64) bool {
	if !long {
		take, stop = stop, take
	}
	return (take == 0 || take > price) && stop < price
}
