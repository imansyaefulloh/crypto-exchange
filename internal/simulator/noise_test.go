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
	for range 100_000 { // About six days.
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

func TestNoise_TradesAboutEveryFiveSeconds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		gateway := &fakeGateway{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		board := newBoard(map[string]fixed.Price{"BTC": 600_000, "ETH": 300_000})
		noise := NewNoise(slog.New(slog.DiscardHandler), gateway, board, []Market{testMarket, {Symbol: "ETH", MaxQty: 20_000}}, 1, &Counter{})
		if err := noise.Run(ctx); err != nil {
			t.Error(err)
		}
		if n := len(gateway.orders); n < 1300 || n > 1600 { // 720 per market
			t.Errorf("%d orders in an hour for two markets, want about 1440", n)
		}
	})
}
