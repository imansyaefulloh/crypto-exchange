package simulator

import (
	"context"
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"golang.org/x/sync/errgroup"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

const (
	// Orders come in bursts, as if someone buys or sells in several pieces.
	// After each order, another piece follows with this chance.
	burstChance = 0.4
	// These are the average times to the next piece, and to the next burst in a
	// normal market. Together, that is about one order per second.
	pieceEvery = 150 * time.Millisecond
	burstEvery = 1600 * time.Millisecond
	// longestPause is the longest time without an order.
	longestPause = 4 * time.Second
	// Most orders are worth a few hundred USDT, and a few are much larger.
	noiseMedianUSDT = 400
	noiseMaxUSDT    = 10_000
	// At this position, only one in ten orders makes it larger.
	noiseLimitUSDT = 30_000
	noiseLean      = 0.4
)

// noiseOrder invents a market order. The trader has no plan, but leans against
// its position, so that it never becomes large.
func noiseOrder(random *rand.Rand, m Market, price fixed.Price, position fixed.Qty) *exchangev1.PlaceOrder {
	side := exchangev1.Side_SIDE_SELL
	if random.Float64() < 0.5-noiseLean*share(position, price, noiseLimitUSDT) {
		side = exchangev1.Side_SIDE_BUY
	}
	usdt := min(noiseMedianUSDT*math.Exp(random.NormFloat64()), noiseMaxUSDT)
	return &exchangev1.PlaceOrder{Symbol: m.Symbol, Side: side, Type: exchangev1.OrderType_ORDER_TYPE_MARKET, Qty: lots(m, price, usdt)}
}

// noisePause returns the time to the next order, and whether that order belongs
// to the same burst as the last one. A wild market has shorter pauses.
//
// Most pauses are short and a few are long, like the times between customers in
// a shop: that is an exponential distribution.
func noisePause(random *rand.Rand, activity float64) (pause time.Duration, sameBurst bool) {
	average := float64(burstEvery) / activity
	if sameBurst = random.Float64() < burstChance; sameBurst {
		average = float64(pieceEvery)
	}
	return min(time.Duration(average*random.ExpFloat64()), longestPause), sameBurst
}

// Noise is a trader without a plan. It keeps the chart moving when nobody else
// is here.
type Noise struct {
	log     *slog.Logger
	gateway exchangev1.OrderGatewayServiceClient
	board   *Board
	markets []Market
	seed    uint64
	account *follower
	counter *Counter
}

// NewNoise returns a noise trader for these markets.
func NewNoise(log *slog.Logger, gateway exchangev1.OrderGatewayServiceClient, board *Board, markets []Market, seed uint64, counter *Counter) *Noise {
	return &Noise{log: log, gateway: gateway, board: board, markets: markets, seed: seed, account: &follower{log: log, gateway: gateway, bot: NoiseID}, counter: counter}
}

// Run trades until ctx is cancelled.
func (n *Noise) Run(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { return n.account.run(ctx) })
	for _, m := range n.markets {
		random := newRandom(n.seed, "noise "+m.Symbol)
		group.Go(func() error {
			var side exchangev1.Side // of the current burst
			for ctx.Err() == nil {
				wait, sameBurst := noisePause(random, n.board.activity(m.Symbol))
				pause(ctx, wait)
				if !sameBurst {
					side = exchangev1.Side_SIDE_UNSPECIFIED
				}
				var err error
				if side, err = n.trade(ctx, random, m, side); err != nil && ctx.Err() == nil {
					n.log.WarnContext(ctx, "couldn't trade", "market", m.Symbol, "error", err)
				}
			}
			return nil
		})
	}
	return group.Wait()
}

// trade sends one order and returns its side. Without a wanted side, it chooses
// one.
func (n *Noise) trade(ctx context.Context, random *rand.Rand, m Market, side exchangev1.Side) (exchangev1.Side, error) {
	price := n.board.price(m.Symbol)
	position, known := n.account.position(m.Symbol)
	if price == 0 || !known || ctx.Err() != nil {
		return side, nil
	}
	order := noiseOrder(random, m, price, position)
	if side != exchangev1.Side_SIDE_UNSPECIFIED {
		order.Side = side
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	_, err := n.gateway.PlaceOrder(ctx, &exchangev1.PlaceOrderRequest{UserId: NoiseID.String(), Order: order})
	if err == nil {
		n.counter.add("noise")
	}
	return order.GetSide(), err
}
