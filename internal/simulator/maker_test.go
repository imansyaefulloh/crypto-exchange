package simulator

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func newBoard(prices map[string]fixed.Price) *Board {
	b := &Board{}
	for symbol, price := range prices {
		b.set(symbol, price)
	}
	return b
}

func TestQuotes_BothSidesAroundTheIndex(t *testing.T) {
	t.Parallel()
	const index = 600_000
	quotes := makeQuotes(testMarket, index, 0)
	bids, asks := map[int64]int64{}, map[int64]int64{}
	for _, q := range quotes {
		switch q.GetSide() {
		case exchangev1.Side_SIDE_BUY:
			bids[q.GetPrice()] = q.GetQty()
		case exchangev1.Side_SIDE_SELL:
			asks[q.GetPrice()] = q.GetQty()
		}
		if q.GetQty() <= 0 || q.GetQty() > int64(testMarket.MaxQty) {
			t.Errorf("bad quantity in %v", q)
		}
	}
	if len(bids) != 19 || len(asks) != 19 {
		t.Fatalf("%d bids and %d asks at different prices, want 19 and 19", len(bids), len(asks))
	}
	var value int64 // In ticks times lots: a tenth of a USDT, and a thousandth of a coin.
	for price, qty := range bids {
		value += price * qty / 10_000
	}
	if value < 370_000 || value > 400_000 {
		t.Errorf("offers to buy for %d USDT, want about 385,000", value)
	}
	for price, qty := range bids {
		if price >= index || price < index*99/100 {
			t.Errorf("bid at %d", price)
		}
		if asks[2*index-price] != qty {
			t.Errorf("no matching ask for the bid at %d", price)
		}
	}
}

func TestQuotes_ShiftAgainstTheInventory(t *testing.T) {
	t.Parallel()
	const index = 600_000
	best := func(position fixed.Qty) (bid, ask, bidQty, askQty int64) {
		ask = math.MaxInt64
		for _, q := range makeQuotes(testMarket, index, position) {
			if q.GetSide() == exchangev1.Side_SIDE_BUY {
				bid, bidQty = max(bid, q.GetPrice()), bidQty+q.GetQty()
			} else {
				ask, askQty = min(ask, q.GetPrice()), askQty+q.GetQty()
			}
		}
		return
	}
	flatBid, flatAsk, _, _ := best(0)
	for _, position := range []fixed.Qty{5_000, 20_000, 10_000_000} { // Long: it wants to sell.
		bid, ask, bidQty, askQty := best(position)
		if bid >= flatBid || ask >= flatAsk || bidQty > askQty {
			t.Errorf("long %d: quotes %d/%d with %d/%d lots; flat is %d/%d", position, bid, ask, bidQty, askQty, flatBid, flatAsk)
		}
		if bidQty == 0 || ask <= bid {
			t.Errorf("long %d: not two-sided: %d/%d with %d lots to buy", position, bid, ask, bidQty)
		}
		shortBid, shortAsk, shortBidQty, shortAskQty := best(-position)
		if shortBid <= flatBid || shortAsk <= flatAsk || shortAskQty > shortBidQty || shortAskQty == 0 {
			t.Errorf("short %d: quotes %d/%d with %d/%d lots", position, shortBid, shortAsk, shortBidQty, shortAskQty)
		}
	}
}

func TestQuotes_WorkForVerySmallPrices(t *testing.T) {
	t.Parallel()
	for _, q := range makeQuotes(testMarket, 3, 0) {
		if q.GetPrice() < 1 {
			t.Errorf("bad price in %v", q)
		}
	}
}

// A long run with random decisions must not build a big position.
// fakeGateway counts calls. The account stream works or fails as told.
type fakeGateway struct {
	exchangev1.OrderGatewayServiceClient
	mu     sync.Mutex
	quotes []time.Time
	orders []*exchangev1.PlaceOrder
	// orderTimes says when each of them arrived.
	orderTimes []time.Time
	streams    int
	failures   int // This many streams and quotes fail first.
}

func (f *fakeGateway) ReplaceQuotes(context.Context, *exchangev1.ReplaceQuotesRequest, ...grpc.CallOption) (*exchangev1.ReplaceQuotesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.quotes) < f.failures {
		f.quotes = append(f.quotes, time.Now())
		return nil, errors.New("gone")
	}
	f.quotes = append(f.quotes, time.Now())
	return &exchangev1.ReplaceQuotesResponse{}, nil
}

func (f *fakeGateway) PlaceOrder(_ context.Context, req *exchangev1.PlaceOrderRequest, _ ...grpc.CallOption) (*exchangev1.PlaceOrderResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders, f.orderTimes = append(f.orders, req.GetOrder()), append(f.orderTimes, time.Now())
	return &exchangev1.PlaceOrderResponse{}, nil
}

func (f *fakeGateway) StreamAccount(ctx context.Context, _ *exchangev1.StreamAccountRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[exchangev1.StreamAccountResponse], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.streams++
	if f.streams <= f.failures {
		return nil, errors.New("gone")
	}
	return &fakeStream{ctx: ctx}, nil
}

// fakeStream sends one account and breaks after a minute.
type fakeStream struct {
	grpc.ClientStream
	ctx  context.Context
	sent bool
}

func (s *fakeStream) Recv() (*exchangev1.StreamAccountResponse, error) {
	if !s.sent {
		s.sent = true
		return &exchangev1.StreamAccountResponse{Positions: []*exchangev1.Position{{Symbol: "BTC", Size: 7}}}, nil
	}
	select {
	case <-s.ctx.Done():
	case <-time.After(time.Minute):
	}
	return nil, errors.New("the API was restarted")
}

func TestMaker_QuotesTwicePerSecondAndSurvivesTheAPI(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		gateway := &fakeGateway{failures: 3}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
		defer cancel()
		maker := NewMaker(slog.New(slog.DiscardHandler), gateway, newBoard(map[string]fixed.Price{"BTC": 600_000}), []Market{testMarket}, &Counter{})
		if err := maker.Run(ctx); err != nil {
			t.Error(err)
		}
		for i := 1; i < len(gateway.quotes); i++ {
			if gap := gateway.quotes[i].Sub(gateway.quotes[i-1]); gap < TickEvery {
				t.Fatalf("only %s between two sets of quotes", gap)
			}
		}
		if len(gateway.quotes) < 560 {
			t.Errorf("quoted %d times in five minutes", len(gateway.quotes))
		}
		if gateway.streams < 6 {
			t.Errorf("followed the account %d times, want again after every failure", gateway.streams)
		}
	})
}

func TestMaker_WaitsUntilItKnowsPriceAndPosition(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		gateway *fakeGateway
		board   *Board
	}{
		"no position": {&fakeGateway{failures: math.MaxInt}, newBoard(map[string]fixed.Price{"BTC": 600_000})},
		"no price":    {&fakeGateway{}, newBoard(nil)},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			_ = NewMaker(slog.New(slog.DiscardHandler), tt.gateway, tt.board, []Market{testMarket}, &Counter{}).Run(ctx)
			if n := len(tt.gateway.quotes); n != 0 {
				t.Errorf("%s: quoted %d times", name, n)
			}
		})
	}
}
