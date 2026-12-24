package simulator

import (
	"context"
	"log/slog"
	"time"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	retryEvery     = time.Second
	publishTimeout = 5 * time.Second
)

// Publisher sends new index prices to the engine.
type Publisher struct {
	log     *slog.Logger
	engine  exchangev1.EngineQueryServiceClient
	publish func(context.Context, *exchangev1.Command) error
	starts  map[string]fixed.Price
	seed    uint64
	board   *Board
	// scenarios may push the prices.
	scenarios *Scenarios
}

// NewPublisher returns a publisher. Prices always return to their start, but
// begin where the engine is now. It
// writes them on the board for the bots.
func NewPublisher(log *slog.Logger, engine exchangev1.EngineQueryServiceClient, publish func(context.Context, *exchangev1.Command) error,
	starts map[string]fixed.Price, seed uint64, board *Board, scenarios *Scenarios,
) *Publisher {
	return &Publisher{log: log, engine: engine, publish: publish, starts: starts, seed: seed, board: board, scenarios: scenarios}
}

// Run sends prices until ctx is cancelled.
func (p *Publisher) Run(ctx context.Context) error {
	markets := p.currentMarkets(ctx)
	prices := make([]*Price, len(markets))
	for i, m := range markets {
		current := fixed.Price(m.GetIndexPrice())
		start, ok := p.starts[m.GetSymbol()]
		if !ok {
			start = current
		}
		prices[i] = NewPrice(start, current, p.seed, m.GetSymbol())
	}

	// A ticker drops ticks when we are late. Old prices are of no use to
	// anyone, so we never catch up.
	ticker := time.NewTicker(TickEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		tick, now := &exchangev1.IndexTick{}, p.scenarios.tick()
		var lowest, highest float64
		for i, m := range markets {
			tick.Prices = append(tick.Prices, &exchangev1.IndexPrice{Symbol: m.GetSymbol(), Price: int64(prices[i].Next(now))})
			lowest, highest = min(lowest, prices[i].distance), max(highest, prices[i].distance)
		}
		p.scenarios.saw(lowest, highest)
		if err := p.send(ctx, tick); err != nil && ctx.Err() == nil {
			p.log.WarnContext(ctx, "couldn't send index prices", "error", err)
			continue
		}
		for _, price := range tick.GetPrices() {
			p.board.set(price.GetSymbol(), fixed.Price(price.GetPrice()))
		}
	}
}

func (p *Publisher) send(ctx context.Context, tick *exchangev1.IndexTick) error {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	return p.publish(ctx, &exchangev1.Command{Action: &exchangev1.Command_IndexTick{IndexTick: tick}})
}

// currentMarkets asks the engine until it answers. It returns nothing when ctx
// ended first.
func (p *Publisher) currentMarkets(ctx context.Context) []*exchangev1.Market {
	for {
		resp, err := p.engine.GetMarkets(ctx, &exchangev1.GetMarketsRequest{})
		if err == nil {
			return resp.GetMarkets()
		}
		if ctx.Err() == nil {
			p.log.WarnContext(ctx, "the engine isn't ready, will retry", "error", err)
		}
		if ctx.Err() != nil {
			return nil
		}
		pause(ctx, retryEvery)
	}
}
