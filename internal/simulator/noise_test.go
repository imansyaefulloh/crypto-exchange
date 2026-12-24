package simulator

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func TestNoise_LeansAgainstItsPosition(t *testing.T) {
	t.Parallel()
	buys := func(position fixed.Qty) float64 {
		random, buys := newRandom(1, "noise"), 0
		for range 10_000 {
			o := noiseOrder(random, testMarket, 600_000, position)
			if o.GetType() != exchangev1.OrderType_ORDER_TYPE_MARKET || o.GetQty() <= 0 || o.GetQty() > 200 {
				t.Fatalf("bad order %v", o)
			}
			if o.GetSide() == exchangev1.Side_SIDE_BUY {
				buys++
			}
		}
		return float64(buys) / 10_000
	}
	if share := buys(0); share < 0.47 || share > 0.53 {
		t.Errorf("without a position, %.0f%% are buys", 100*share)
	}
	if long, short := buys(100_000), buys(-100_000); long > 0.2 || long == 0 || short < 0.8 || short == 1 {
		t.Errorf("buys: %.0f%% when long, %.0f%% when short", 100*long, 100*short)
	}
}

func TestNoise_PositionStaysSmall(t *testing.T) {
	t.Parallel()
	random := newRandom(5, "noise")
	var position, worst fixed.Qty
	for range 100_000 { // More than a day.
		o := noiseOrder(random, testMarket, 600_000, position)
		if o.GetSide() == exchangev1.Side_SIDE_BUY {
			position += fixed.Qty(o.GetQty())
		} else {
			position -= fixed.Qty(o.GetQty())
		}
		worst = max(worst, position, -position)
	}
	if value, _ := fixed.Notional(600_000, worst); value > 100_000*fixed.USDTScale {
		t.Errorf("the position reached %s USDT", value)
	}
}

// tradeFor lets a noise trader trade in one market, with an index that moves by
// this much twice per second. It returns the times and the orders.
func tradeFor(t *testing.T, length time.Duration, move float64) (times []time.Time, orders []*exchangev1.PlaceOrder) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		gateway := &fakeGateway{}
		ctx, cancel := context.WithTimeout(t.Context(), length)
		defer cancel()
		board := newBoard(map[string]fixed.Price{"BTC": 600_000})
		go func() {
			for up := true; ctx.Err() == nil; up = !up {
				pause(ctx, TickEvery)
				price := 600_000.0
				if up {
					price *= 1 + move
				}
				board.set("BTC", fixed.Price(price))
			}
		}()
		if err := NewNoise(slog.New(slog.DiscardHandler), gateway, board, []Market{testMarket}, 1, &Counter{}).Run(ctx); err != nil {
			t.Error(err)
		}
		times, orders = gateway.orderTimes, gateway.orders
	})
	return times, orders
}

func TestNoise_TradesAboutOncePerSecondButUnevenly(t *testing.T) {
	t.Parallel()
	times, orders := tradeFor(t, time.Hour, usualMove)
	if n := len(times); n < 3200 || n > 4000 {
		t.Errorf("%d orders in an hour, want about 3600", n)
	}
	var quick, slow, sameSide int
	for i := 1; i < len(times); i++ {
		gap := times[i].Sub(times[i-1])
		if gap > longestPause {
			t.Fatalf("nothing happened for %s", gap)
		}
		if gap < 300*time.Millisecond {
			quick++
		}
		if gap > 2*time.Second {
			slow++
		}
		if orders[i].GetSide() == orders[i-1].GetSide() {
			sameSide++
		}
	}
	if share := float64(quick) / float64(len(times)); share < 0.3 || share > 0.7 {
		t.Errorf("%.0f%% of the orders follow quickly, want bursts", 100*share)
	}
	if share := float64(slow) / float64(len(times)); share < 0.05 {
		t.Errorf("only %.0f%% of the pauses are long, want quiet moments", 100*share)
	}
	// Otherwise, the price would jump between bid and ask all the time.
	if share := float64(sameSide) / float64(len(times)); share < 0.6 || share > 0.85 {
		t.Errorf("%.0f%% of the orders have the side of the last one, want streaks", 100*share)
	}
}

func TestNoise_TradesMoreWhenTheMarketIsWild(t *testing.T) {
	t.Parallel()
	calm, _ := tradeFor(t, 20*time.Minute, usualMove/5)
	usual, _ := tradeFor(t, 20*time.Minute, usualMove)
	crash, _ := tradeFor(t, 20*time.Minute, 20*usualMove)
	if len(calm)*10 > len(usual)*8 || len(crash) < 2*len(usual) {
		t.Errorf("%d orders when calm, %d usually, %d in a crash", len(calm), len(usual), len(crash))
	}
	if len(crash) > 4*len(usual) {
		t.Errorf("%d orders in a crash are too many for a small server, usually %d", len(crash), len(usual))
	}
}

func TestNoise_TradesInEveryMarket(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		gateway := &fakeGateway{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		board := newBoard(map[string]fixed.Price{"BTC": 600_000, "ETH": 300_000})
		noise := NewNoise(slog.New(slog.DiscardHandler), gateway, board, []Market{testMarket, {Symbol: "ETH", MaxQty: 20_000}}, 1, &Counter{})
		if err := noise.Run(ctx); err != nil {
			t.Error(err)
		}
		count := map[string]int{}
		for _, o := range gateway.orders {
			count[o.GetSymbol()]++
		}
		if count["BTC"] < 20 || count["ETH"] < 20 {
			t.Errorf("orders per market: %v", count)
		}
	})
}
