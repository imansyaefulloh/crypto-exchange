//go:build integration

package trading

import (
	"context"
	"errors"
	"sync"
	"testing"
	"uuid"

	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/testkit"
)

type fakeEngine struct {
	exchangev1.EngineQueryServiceClient
}

func (fakeEngine) GetMarkets(context.Context, *exchangev1.GetMarketsRequest, ...grpc.CallOption) (*exchangev1.GetMarketsResponse, error) {
	return &exchangev1.GetMarketsResponse{Markets: []*exchangev1.Market{{Symbol: "BTC", PriceDecimals: 1, QtyDecimals: 3, MaxQty: 1000, MaxLeverage: 50}}}, nil
}

func (fakeEngine) GetAccount(_ context.Context, r *exchangev1.GetAccountRequest, _ ...grpc.CallOption) (*exchangev1.GetAccountResponse, error) {
	switch r.GetUserId() {
	case withOrder.String():
		return &exchangev1.GetAccountResponse{Markets: []*exchangev1.MarketUse{{Symbol: "BTC", OpenOrders: 1}}}, nil
	case withShort.String():
		return &exchangev1.GetAccountResponse{Positions: []*exchangev1.Position{{Symbol: "ETH", Size: 9}, {Symbol: "BTC", Size: -1, MarkPrice: 600_000}}}, nil
	case withClosing.String():
		return &exchangev1.GetAccountResponse{Positions: []*exchangev1.Position{{Symbol: "BTC", Size: 1, MarkPrice: 600_000, Closing: true}}}, nil
	case withPosition.String():
		return &exchangev1.GetAccountResponse{Positions: []*exchangev1.Position{{Symbol: "BTC", Size: 1, MarkPrice: 600_000}}}, nil
	}
	return &exchangev1.GetAccountResponse{Positions: []*exchangev1.Position{{Symbol: "ETH", Size: 1}}}, nil
}

var withOrder, withPosition, withShort, withClosing = uuid.New(), uuid.New(), uuid.New(), uuid.New()

type outbox struct {
	mu   sync.Mutex
	sent []*exchangev1.Command
	err  error
}

func (o *outbox) publish(_ context.Context, cmd *exchangev1.Command) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.err == nil {
		o.sent = append(o.sent, cmd)
	}
	return o.err
}

var order = NewOrder{Symbol: "BTC", Side: "buy", Type: "limit", Price: "60000.5", Qty: "0.1"}

func TestPlace_SendsTicksAndLots(t *testing.T) {
	t.Parallel()
	out := &outbox{}
	user := uuid.New()
	id, err := New(nil, testkit.Redis(t), out.publish, fakeEngine{}).Place(t.Context(), user, order, "k")
	if err != nil {
		t.Fatal(err)
	}
	p := out.sent[0].GetPlaceOrder()
	if out.sent[0].GetUserId() != user.String() || p.GetOrderId() != id.String() || p.GetPrice() != 600_005 || p.GetQty() != 100 ||
		p.GetSide() != exchangev1.Side_SIDE_BUY || p.GetType() != exchangev1.OrderType_ORDER_TYPE_LIMIT {
		t.Errorf("sent %v", out.sent[0])
	}
}

func TestPlace_RefusesNumbersBetweenTwoSteps(t *testing.T) {
	t.Parallel()
	s := New(nil, testkit.Redis(t), (&outbox{}).publish, fakeEngine{})
	for want, change := range map[error]func(*NewOrder){
		ErrPrice:    func(o *NewOrder) { o.Price = "60000.55" },
		ErrQuantity: func(o *NewOrder) { o.Qty = "0.0001" },
		ErrMarket:   func(o *NewOrder) { o.Symbol = "DOGE" },
		ErrOrder:    func(o *NewOrder) { o.Side = "hold" },
	} {
		o := order
		change(&o)
		if _, err := s.Place(t.Context(), uuid.New(), o, "k"); !errors.Is(err, want) {
			t.Errorf("error = %v, want %v", err, want)
		}
	}
}

func TestPlace_RepeatingAKeyReturnsTheFirstOrder(t *testing.T) {
	t.Parallel()
	out := &outbox{}
	s := New(nil, testkit.Redis(t), out.publish, fakeEngine{})
	user := uuid.New()
	ids := make(chan uuid.UUID, 10)
	var wg sync.WaitGroup
	for range cap(ids) {
		wg.Go(func() {
			id, err := s.Place(t.Context(), user, order, "k")
			if err != nil {
				t.Error(err)
			}
			ids <- id
		})
	}
	wg.Wait()
	close(ids)
	first := <-ids
	for id := range ids {
		if id != first {
			t.Errorf("one key created orders %s and %s", first, id)
		}
	}
	changed := order
	changed.Qty = "0.2"
	if _, err := s.Place(t.Context(), user, changed, "k"); !errors.Is(err, ErrKeyReused) {
		t.Errorf("another order: error = %v, want ErrKeyReused", err)
	}
	if id, err := s.Place(t.Context(), uuid.New(), order, "k"); err != nil || id == first {
		t.Errorf("another user got %s, %v", id, err)
	}
}

func TestPlace_NeedsRedisAndKafka(t *testing.T) {
	t.Parallel()
	out := &outbox{}
	if _, err := New(nil, testkit.BrokenRedis(t), out.publish, fakeEngine{}).Place(t.Context(), uuid.New(), order, "k"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Redis: error = %v, want ErrUnavailable", err)
	}
	if len(out.sent) != 0 {
		t.Error("an order was sent without protection against repeats")
	}
	out.err = errors.New("kafka is down")
	if _, err := New(nil, testkit.Redis(t), out.publish, fakeEngine{}).Place(t.Context(), uuid.New(), order, "k"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Kafka: error = %v, want ErrUnavailable", err)
	}
}

func TestPlace_MarketOrdersHaveNoPrice(t *testing.T) {
	t.Parallel()
	out := &outbox{}
	s := New(nil, testkit.Redis(t), out.publish, fakeEngine{})
	o := order
	o.Type, o.ReduceOnly = "market", true
	if _, err := s.Place(t.Context(), uuid.New(), o, "k"); !errors.Is(err, ErrPrice) {
		t.Errorf("with a price: error = %v, want ErrPrice", err)
	}
	o.Price = ""
	if _, err := s.Place(t.Context(), uuid.New(), o, "k"); err != nil {
		t.Fatal(err)
	}
	if p := out.sent[0].GetPlaceOrder(); p.GetType() != exchangev1.OrderType_ORDER_TYPE_MARKET || !p.GetReduceOnly() || p.GetPrice() != 0 {
		t.Errorf("sent %v", p)
	}
}

func TestSetLeverage_ChecksBeforeAsking(t *testing.T) {
	t.Parallel()
	out := &outbox{}
	s := New(nil, nil, out.publish, fakeEngine{})
	for _, tt := range []struct {
		user     uuid.UUID
		symbol   string
		leverage int64
		want     error
	}{
		{uuid.New(), "BTC", 0, ErrLeverage},
		{uuid.New(), "BTC", 51, ErrLeverage},
		{uuid.New(), "DOGE", 5, ErrMarket},
		{withOrder, "BTC", 5, ErrLeverageInUse},
		{withPosition, "BTC", 5, ErrLeverageInUse},
		{uuid.New(), "BTC", 50, nil},
	} {
		if err := s.SetLeverage(t.Context(), tt.user, tt.symbol, tt.leverage); !errors.Is(err, tt.want) {
			t.Errorf("%s %dx: error = %v, want %v", tt.symbol, tt.leverage, err, tt.want)
		}
	}
	if len(out.sent) != 1 || out.sent[0].GetSetLeverage().GetLeverage() != 50 {
		t.Errorf("sent %v, want only the valid change", out.sent)
	}
}

func TestSetTriggers_ChecksBeforeAsking(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		user               uuid.UUID
		symbol, take, stop string
		want               error
		sent               []int64
	}{
		{withPosition, "BTC", "61000.5", "59000", nil, []int64{610_005, 590_000}},
		{withPosition, "BTC", "61000", "", nil, []int64{610_000, 0}},
		{withPosition, "BTC", "", "", nil, []int64{0, 0}},
		{withShort, "BTC", "59000", "61000", nil, []int64{590_000, 610_000}},
		{withPosition, "BTC", "60000", "", ErrTrigger, nil},
		{withPosition, "BTC", "", "60000", ErrTrigger, nil},
		{withShort, "BTC", "61000", "", ErrTrigger, nil},
		{withShort, "BTC", "", "59000", ErrTrigger, nil},
		{withPosition, "BTC", "61000.55", "", ErrPrice, nil},
		{withPosition, "BTC", "", "0", ErrPrice, nil},
		{withPosition, "BTC", "", "-5", ErrPrice, nil},
		{withClosing, "BTC", "61000", "", ErrClosing, nil},
		{withOrder, "BTC", "61000", "", ErrNoPosition, nil},
		{withPosition, "DOGE", "61000", "", ErrMarket, nil},
	} {
		out := &outbox{}
		if err := New(nil, nil, out.publish, fakeEngine{}).SetTriggers(t.Context(), tt.user, tt.symbol, tt.take, tt.stop); !errors.Is(err, tt.want) {
			t.Errorf("%q/%q: error = %v, want %v", tt.take, tt.stop, err, tt.want)
		}
		if (tt.want == nil) != (len(out.sent) == 1) {
			t.Fatalf("%q/%q: sent %v", tt.take, tt.stop, out.sent)
		}
		if tt.want == nil {
			if c := out.sent[0].GetSetTriggers(); c.GetTakeProfit() != tt.sent[0] || c.GetStopLoss() != tt.sent[1] {
				t.Errorf("sent %v, want %v", c, tt.sent)
			}
		}
	}
}

func TestPlace_ChecksTriggers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		change func(*NewOrder)
		want   error
	}{
		{func(o *NewOrder) { o.TakeProfit, o.StopLoss = "61000", "59000" }, nil},
		{func(o *NewOrder) { o.TakeProfit = "60000.5" }, ErrTrigger},
		{func(o *NewOrder) { o.StopLoss = "60001" }, ErrTrigger},
		{func(o *NewOrder) { o.Side, o.TakeProfit, o.StopLoss = "sell", "59000", "61000" }, nil},
		{func(o *NewOrder) { o.Side, o.StopLoss = "sell", "59000" }, ErrTrigger},
		{func(o *NewOrder) { o.ReduceOnly, o.StopLoss = true, "59000" }, ErrTrigger},
		{func(o *NewOrder) { o.StopLoss = "x" }, ErrPrice},
		// Only the engine knows the newest price, so it decides about this one.
		{func(o *NewOrder) { o.Type, o.Price, o.TakeProfit = "market", "", "1" }, nil},
	} {
		o, out := order, &outbox{}
		tt.change(&o)
		if _, err := New(nil, testkit.Redis(t), out.publish, fakeEngine{}).Place(t.Context(), uuid.New(), o, "k"); !errors.Is(err, tt.want) {
			t.Errorf("%+v: error = %v, want %v", o, err, tt.want)
		}
	}
}

func TestFundingRates_NewestFirst(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO funding_rates (symbol, settled_at, rate, mark_price)
		SELECT CASE WHEN i % 2 = 0 THEN 'BTC' ELSE 'ETH' END, to_timestamp(i), i, 600000 FROM generate_series(1, 200) i`); err != nil {
		t.Fatal(err)
	}
	s := New(pool, nil, nil, fakeEngine{})
	m, rates, err := s.FundingRates(t.Context(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if m.GetSymbol() != "BTC" || len(rates) != PageSize || rates[0].Rate != 200 || rates[1].Rate != 198 {
		t.Errorf("market %v with %d rates, first %+v", m, len(rates), rates[0])
	}
	if _, _, err := s.FundingRates(t.Context(), "DOGE"); !errors.Is(err, ErrMarket) {
		t.Errorf("unknown market: %v", err)
	}
}
