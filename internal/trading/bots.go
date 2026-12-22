package trading

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// ErrNotABot means that a normal user was named where only bots are allowed.
var ErrNotABot = errors.New("not a bot account")

// CheckBot returns ErrNotABot for everyone who isn't one of our bots.
func (s *Service) CheckBot(ctx context.Context, userID uuid.UUID) error {
	isBot, err := db.New(s.db).IsBot(ctx, userID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if !isBot {
		return ErrNotABot
	}
	return nil
}

// PlaceForBot is like Place, but with ticks and lots, and without a key: a bot
// doesn't repeat an order, because a second later it has a better one.
func (s *Service) PlaceForBot(ctx context.Context, bot uuid.UUID, p *exchangev1.PlaceOrder) (uuid.UUID, error) {
	m, err := s.market(ctx, p.GetSymbol())
	if err != nil {
		return uuid.UUID{}, err
	}
	if err := check(m, p); err != nil {
		return uuid.UUID{}, err
	}
	id := uuid.NewV7()
	p.OrderId = id.String()
	return id, s.send(ctx, &exchangev1.Command{UserId: bot.String(), Action: &exchangev1.Command_PlaceOrder{PlaceOrder: p}})
}

// ReplaceQuotes replaces all orders of a bot in one market. The engine refuses
// bad quotes one by one.
func (s *Service) ReplaceQuotes(ctx context.Context, bot uuid.UUID, r *exchangev1.ReplaceQuotes) error {
	if _, err := s.market(ctx, r.GetSymbol()); err != nil {
		return err
	}
	for _, q := range r.GetQuotes() {
		q.OrderId = uuid.NewV7().String()
	}
	return s.send(ctx, &exchangev1.Command{UserId: bot.String(), Action: &exchangev1.Command_ReplaceQuotes{ReplaceQuotes: r}})
}
