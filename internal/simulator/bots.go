package simulator

import (
	"context"
	"hash/fnv"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// The accounts of the bots. The migration that creates them has the same ids.
var (
	MakerID = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	NoiseID = uuid.MustParse("00000000-0000-7000-8000-000000000002")
)

// requestTimeout is short, because old orders are worth nothing.
const requestTimeout = 2 * time.Second

// Market holds what a bot must know about a market.
type Market struct {
	Symbol string
	MaxQty fixed.Qty
}

// Board shows the newest index prices to the bots.
type Board struct {
	mu     sync.Mutex
	prices map[string]fixed.Price
}

func (b *Board) set(symbol string, price fixed.Price) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.prices == nil {
		b.prices = map[string]fixed.Price{}
	}
	b.prices[symbol] = price
}

// price returns 0 before the first tick.
func (b *Board) price(symbol string) fixed.Price {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.prices[symbol]
}

// follower always knows the positions of one bot.
type follower struct {
	log     *slog.Logger
	gateway exchangev1.OrderGatewayServiceClient
	bot     uuid.UUID

	mu        sync.Mutex
	positions map[string]fixed.Qty // nil until the first answer
}

// run follows the account until ctx is cancelled, and reconnects after errors.
func (f *follower) run(ctx context.Context) error {
	for ctx.Err() == nil {
		if err := f.follow(ctx); err != nil && ctx.Err() == nil {
			f.log.WarnContext(ctx, "lost the account stream, will reconnect", "bot", f.bot, "error", err)
		}
		pause(ctx, retryEvery)
	}
	return nil
}

func (f *follower) follow(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // This also ends the stream.
	stream, err := f.gateway.StreamAccount(ctx, &exchangev1.StreamAccountRequest{UserId: f.bot.String()})
	if err != nil {
		return err
	}
	for {
		account, err := stream.Recv()
		if err != nil {
			return err
		}
		positions := map[string]fixed.Qty{}
		for _, p := range account.GetPositions() {
			positions[p.GetSymbol()] = fixed.Qty(p.GetSize())
		}
		f.mu.Lock()
		f.positions = positions
		f.mu.Unlock()
	}
}

// position returns false until the account is known. After a lost connection it
// returns the last known position.
func (f *follower) position(symbol string) (fixed.Qty, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.positions[symbol], f.positions != nil
}

// pause waits, but not longer than ctx.
func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// newRandom returns a generator of its own for each purpose, so that one can't
// disturb the other.
func newRandom(seed uint64, purpose string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(purpose))               // A hash never fails.
	return rand.New(rand.NewPCG(seed, h.Sum64())) //nolint:gosec // a simulation needs no secret randomness
}

// lots returns the quantity that is worth about this many USDT.
func lots(m Market, price fixed.Price, usdt float64) int64 {
	one, err := fixed.Notional(price, 1)
	if err != nil || one <= 0 {
		return 1
	}
	return min(max(1, int64(usdt*float64(fixed.USDTScale)/float64(one))), int64(m.MaxQty))
}

// share returns how much of its limit a position uses, from -1 to 1.
func share(position fixed.Qty, price fixed.Price, limitUSDT float64) float64 {
	// One tick times one lot is 0.0001 USDT.
	value := float64(position) * float64(price) / 10_000
	return min(max(value/limitUSDT, -1), 1)
}
