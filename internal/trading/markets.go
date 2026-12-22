package trading

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// settingsLifetime is how long we use the settings of a market, such as its
// tick size, without asking the engine again.
const settingsLifetime = time.Minute

// bookDepth is the number of prices shown on each side of the book.
const bookDepth = 20

// Markets returns all markets with their current prices.
func (s *Service) Markets(ctx context.Context) ([]*exchangev1.Market, error) {
	resp, err := s.engine.GetMarkets(ctx, &exchangev1.GetMarketsRequest{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return resp.GetMarkets(), nil
}

// market returns the settings of one market. Its prices may be old.
func (s *Service) market(ctx context.Context, symbol string) (*exchangev1.Market, error) {
	all, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	m := all[symbol]
	if m == nil {
		return nil, ErrMarket
	}
	return m, nil
}

// Settings returns the markets by symbol. Their prices may be old.
func (s *Service) Settings(ctx context.Context) (map[string]*exchangev1.Market, error) {
	s.mu.Lock()
	markets, age := s.markets, time.Since(s.loadedAt)
	s.mu.Unlock()
	if markets != nil && age < settingsLifetime {
		return markets, nil
	}

	// The lock isn't held while we wait for the engine. Two requests may ask at
	// the same time, which does no harm.
	list, err := s.Markets(ctx)
	if err != nil {
		if markets != nil {
			return markets, nil // Old settings are better than none.
		}
		return nil, err
	}
	markets = map[string]*exchangev1.Market{}
	for _, m := range list {
		markets[m.GetSymbol()] = m
	}
	s.mu.Lock()
	s.markets, s.loadedAt = markets, time.Now()
	s.mu.Unlock()
	return markets, nil
}

// Book returns the best prices of a market together with its settings.
func (s *Service) Book(ctx context.Context, symbol string) (*exchangev1.GetBookResponse, *exchangev1.Market, error) {
	m, err := s.market(ctx, symbol)
	if err != nil {
		return nil, nil, err
	}
	book, err := s.engine.GetBook(ctx, &exchangev1.GetBookRequest{Symbol: symbol, Depth: bookDepth})
	if status.Code(err) == codes.NotFound {
		return nil, nil, ErrMarket
	} else if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return book, m, nil
}
