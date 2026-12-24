package simulator

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// fakeEngine knows the current prices, after failing a few times.
type fakeEngine struct {
	exchangev1.EngineQueryServiceClient
	failures int
	asked    int
}

func (f *fakeEngine) GetMarkets(context.Context, *exchangev1.GetMarketsRequest, ...grpc.CallOption) (*exchangev1.GetMarketsResponse, error) {
	f.asked++
	if f.asked <= f.failures {
		return nil, errors.New("not ready")
	}
	return &exchangev1.GetMarketsResponse{Markets: []*exchangev1.Market{
		{Symbol: "BTC", IndexPrice: 650_000}, {Symbol: "ETH", IndexPrice: 300_000},
	}}, nil
}

var starts = map[string]fixed.Price{"BTC": 600_000, "ETH": 300_000}

// runFor runs a publisher for some simulated time. No real time passes.
func runFor(t *testing.T, d time.Duration, engine *fakeEngine, publish func(context.Context, *exchangev1.Command) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	if err := NewPublisher(slog.New(slog.DiscardHandler), engine, publish, starts, 1, &Board{}, &Scenarios{}).Run(ctx); err != nil {
		t.Error(err)
	}
}

func TestPublisher_TwoTicksPerSecondForAllMarkets(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var ticks []*exchangev1.IndexTick
		runFor(t, 10*time.Second+time.Millisecond, &fakeEngine{}, func(_ context.Context, cmd *exchangev1.Command) error {
			ticks = append(ticks, cmd.GetIndexTick())
			return nil
		})
		if len(ticks) != 20 {
			t.Fatalf("%d ticks in ten seconds, want 20", len(ticks))
		}
		btc, eth := ticks[0].GetPrices()[0], ticks[0].GetPrices()[1]
		if btc.GetSymbol() != "BTC" || eth.GetSymbol() != "ETH" {
			t.Errorf("markets = %v", ticks[0])
		}
		if btc.GetPrice() < 648_000 || btc.GetPrice() > 652_000 {
			t.Errorf("the first price is %d, want about 650000, where the engine was", btc.GetPrice())
		}
	})
}

func TestPublisher_WaitsForTheEngine(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		engine, ticks := &fakeEngine{failures: 3}, 0
		runFor(t, 10*time.Second, engine, func(context.Context, *exchangev1.Command) error { ticks++; return nil })
		if engine.asked != 4 || ticks == 0 {
			t.Errorf("asked %d times and sent %d ticks", engine.asked, ticks)
		}
	})
}

func TestPublisher_OldTicksDontPileUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var sent []time.Duration
		begin := time.Now()
		runFor(t, 12*time.Second, &fakeEngine{}, func(context.Context, *exchangev1.Command) error {
			sent = append(sent, time.Since(begin))
			if len(sent) == 1 {
				time.Sleep(4900 * time.Millisecond) // Kafka is slow for a while.
			}
			return nil
		})
		// A ticker keeps at most one tick for later. Catching up would send 24.
		if len(sent) > 16 {
			t.Errorf("%d ticks were sent, so old ones piled up: %v", len(sent), sent)
		}
	})
}

func TestPublisher_ContinuesAfterAnError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		runFor(t, 5*time.Second, &fakeEngine{}, func(context.Context, *exchangev1.Command) error {
			calls++
			return errors.New("no broker")
		})
		if calls < 5 {
			t.Errorf("gave up after %d calls", calls)
		}
	})
}

func TestPublisher_TellsScenariosHowFarPricesAre(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		// Bitcoin is at 650,000 already.
		far, scenarios := map[string]fixed.Price{"BTC": 200_000, "ETH": 300_000}, &Scenarios{}
		publish := func(context.Context, *exchangev1.Command) error { return nil }
		if err := NewPublisher(slog.New(slog.DiscardHandler), &fakeEngine{}, publish, far, 1, &Board{}, scenarios).Run(ctx); err != nil {
			t.Error(err)
		}
		if err := scenarios.Start("pump"); !errors.Is(err, ErrTooFar) {
			t.Errorf("a pump at three times the start: %v", err)
		}
		if err := scenarios.Start("crash"); err != nil {
			t.Errorf("a crash back towards the start: %v", err)
		}
	})
}
