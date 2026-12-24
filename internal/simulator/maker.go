package simulator

import (
	"context"
	"log/slog"
	"math"

	"golang.org/x/sync/errgroup"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// quoteEvery is the shortest time between two sets of quotes.
// Every index price gets its own quotes, or the order book would lag behind.
const quoteEvery = TickEvery

const (
	// The orders on each side are this fraction of the price apart. The nearest
	// one is nearestLevel of these steps away from the middle, and the last one
	// farthestLevel, which is 0.2%.
	levelStep     = 0.0001
	nearestLevel  = 2
	farthestLevel = 20
	// An order that is n steps away has n times this value. Together, one side
	// offers about 385,000 USDT.
	usdtPerStep = 1_850

	// With a position of this value, the quotes are moved by maxShift.
	makerLimitUSDT = 500_000
	maxShift       = 0.001
	// minSize is what remains of the quantity on the side that would make a
	// large position even larger.
	minSize = 0.2
)

// makeQuotes returns the bids and asks around the index price.
//
// A market maker earns from the distance between both, but doesn't want to bet
// on the price. When it holds a long position, it lowers all its prices: that
// attracts buyers and puts off sellers, until the position is gone.
func makeQuotes(m Market, index fixed.Price, position fixed.Qty) []*exchangev1.Quote {
	used := share(position, index, makerLimitUSDT)
	middle := float64(index) * (1 - used*maxShift)
	quotes := make([]*exchangev1.Quote, 0, 2*(farthestLevel-nearestLevel+1))
	for step := nearestLevel; step <= farthestLevel; step++ {
		// Every level is at least one tick further away than the last one.
		distance := max(middle*levelStep*float64(step), float64(step-nearestLevel+1))
		usdt := float64(usdtPerStep * step)
		quotes = append(quotes,
			&exchangev1.Quote{
				Side: exchangev1.Side_SIDE_BUY, Price: max(1, int64(math.Round(middle-distance))),
				Qty: lots(m, index, usdt*(1-(1-minSize)*max(used, 0))),
			},
			&exchangev1.Quote{
				Side: exchangev1.Side_SIDE_SELL, Price: int64(math.Round(middle + distance)),
				Qty: lots(m, index, usdt*(1-(1-minSize)*max(-used, 0))),
			})
	}
	return quotes
}

// Maker is the market maker: it always offers to buy and to sell, so that
// everybody else finds someone to trade with.
type Maker struct {
	log     *slog.Logger
	gateway exchangev1.OrderGatewayServiceClient
	board   *Board
	markets []Market
	account *follower
	counter *Counter
}

// NewMaker returns a market maker for these markets.
func NewMaker(log *slog.Logger, gateway exchangev1.OrderGatewayServiceClient, board *Board, markets []Market, counter *Counter) *Maker {
	return &Maker{log: log, gateway: gateway, board: board, markets: markets, account: &follower{log: log, gateway: gateway, bot: MakerID}, counter: counter}
}

// Run quotes until ctx is cancelled.
func (k *Maker) Run(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { return k.account.run(ctx) })
	for _, m := range k.markets {
		group.Go(func() error {
			for ctx.Err() == nil {
				if err := k.quote(ctx, m); err != nil && ctx.Err() == nil {
					k.log.WarnContext(ctx, "couldn't quote", "market", m.Symbol, "error", err)
				}
				pause(ctx, quoteEvery)
			}
			return nil
		})
	}
	return group.Wait()
}

func (k *Maker) quote(ctx context.Context, m Market) error {
	price := k.board.price(m.Symbol)
	position, known := k.account.position(m.Symbol)
	if price == 0 || !known {
		return nil // Quoting without knowing them would be a blind bet.
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	_, err := k.gateway.ReplaceQuotes(ctx, &exchangev1.ReplaceQuotesRequest{
		UserId: MakerID.String(), Quotes: &exchangev1.ReplaceQuotes{Symbol: m.Symbol, Quotes: makeQuotes(m, price, position)},
	})
	if err == nil {
		k.counter.add("maker")
	}
	return err
}
