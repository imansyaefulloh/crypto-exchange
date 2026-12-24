package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/candles"
	"crypto-exchange/internal/trading"
)

// recorder is a hub that remembers what was published.
type recorder struct {
	mu   sync.Mutex
	sent []string
	// watching is the user who looks at their account.
	watching string
}

func (r *recorder) add(channel string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, channel+" "+string(data))
}

func (r *recorder) Publish(channel string, value any)      { r.add(channel, value) }
func (r *recorder) PublishState(channel string, value any) { r.add(channel, value) }
func (r *recorder) PublishAccount(user string, value any)  { r.add("@"+user, value) }
func (r *recorder) Watching(user string) bool              { return user == r.watching }

// take returns what was published since the last call.
func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	sent := r.sent
	r.sent = nil
	return sent
}

// countingEngine counts the questions to the engine.
type countingEngine struct {
	fakeTrading
	books, markets, accounts *int
	err                      *error
}

func (c countingEngine) Book(ctx context.Context, symbol string) (*exchangev1.GetBookResponse, *exchangev1.Market, error) {
	*c.books++
	if *c.err != nil {
		return nil, nil, *c.err
	}
	return c.fakeTrading.Book(ctx, symbol)
}

func (c countingEngine) Markets(ctx context.Context) ([]*exchangev1.Market, error) {
	*c.markets++
	return c.fakeTrading.Markets(ctx)
}

type countingAccounts struct {
	fakeAccounts
	calls *int
}

func (c countingAccounts) Balance(ctx context.Context, user uuid.UUID) (accounts.Balance, error) {
	*c.calls++
	return c.fakeAccounts.Balance(ctx, user)
}

var (
	ana = uuid.MustParse("00000000-0000-4000-8000-00000000000a")
	ben = uuid.MustParse("00000000-0000-4000-8000-00000000000b")
)

func newTestFeed(t *testing.T) (*Feed, *recorder, countingEngine) {
	t.Helper()
	r := &recorder{watching: ana.String()}
	engine := countingEngine{books: new(int), markets: new(int), accounts: new(int), err: new(error)}
	f := newFeed(slog.New(slog.DiscardHandler), r, engine, countingAccounts{calls: engine.accounts}, fakeCandles{})
	return f, r, engine
}

func tradeEvents() *exchangev1.Events {
	fill := func(order uuid.UUID, user uuid.UUID, fee, pnl int64) *exchangev1.Fill {
		return &exchangev1.Fill{OrderId: order.String(), UserId: user.String(), Fee: fee, RealizedPnl: pnl}
	}
	return &exchangev1.Events{CommandOffset: 7, TimeMs: 1000, Events: []*exchangev1.Event{
		{Kind: &exchangev1.Event_Trade{Trade: &exchangev1.Trade{
			Symbol: "BTC", TradeId: 3, Price: 600_005, Qty: 100, TakerSide: exchangev1.Side_SIDE_SELL,
			Maker: fill(orderID, ana, 5, 0), Taker: fill(uuid.New(), ben, 9, -7),
		}}},
		{Kind: &exchangev1.Event_OrderChanged{OrderChanged: &exchangev1.OrderChanged{
			OrderId: orderID.String(), UserId: ana.String(), Symbol: "BTC", Side: exchangev1.Side_SIDE_BUY, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT,
			Price: 600_005, Qty: 200, Filled: 100, Status: exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED,
		}}},
		{Kind: &exchangev1.Event_AccountChanged{AccountChanged: &exchangev1.AccountChanged{UserId: ana.String()}}},
		{Kind: &exchangev1.Event_AccountChanged{AccountChanged: &exchangev1.AccountChanged{UserId: ben.String()}}},
	}}
}

func TestFeed_PublicTradesHaveNoUserIDs(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	f.handle(t.Context(), tradeEvents())
	want := `trades:BTC {"id":"3","price":"60000.5","quantity":"0.100","side":"sell","time":"1970-01-01T00:00:01Z"}`
	public := 0
	for _, sent := range r.take() {
		if strings.HasPrefix(sent, "@") {
			continue
		}
		public++
		if sent != want {
			t.Errorf("got  %s\nwant %s", sent, want)
		}
	}
	if public != 1 {
		t.Errorf("%d public messages, want 1", public)
	}
}

func TestFeed_UsersGetTheirOwnOrdersAndFills(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	f.handle(t.Context(), tradeEvents())
	private := strings.Join(r.take(), "\n")
	for _, want := range []string{
		`@` + ana.String() + ` {"type":"fill","fill":{"trade_id":"3","order_id":"` + orderID.String() + `","symbol":"BTC","side":"buy",` +
			`"price":"60000.5","quantity":"0.100","fee":"0.000005","realized_pnl":"0.000000","role":"maker"}}`,
		`{"type":"order","order":{"id":"` + orderID.String() + `","symbol":"BTC","side":"buy","type":"limit","price":"60000.5","quantity":"0.200",` +
			`"filled":"0.100","status":"partially_filled","reason":"","reduce_only":false,"take_profit":null,"stop_loss":null,"version":7,"created_at":"1970-01-01T00:00:01Z"}}`,
	} {
		if !strings.Contains(private, want) {
			t.Errorf("missing %s\nin %s", want, private)
		}
	}
	if strings.Contains(private, ben.String()) {
		t.Errorf("messages for a user who isn't watching: %s", private)
	}
}

func TestFeed_AsksTheEngineOnlyAfterAChange(t *testing.T) {
	t.Parallel()
	f, r, engine := newTestFeed(t)
	f.flush(t.Context()) // After a start, everything is unknown.
	first := strings.Join(r.take(), "\n")
	if !strings.Contains(first, `book:BTC {"bids":[["60000.0","1.500"]],"asks":[]}`) || !strings.Contains(first, `ticker:BTC {"index_price":"60000.0","mark_price":"60000.5","last_price":null,"funding_rate":"-0.000125","next_funding_at":"1970-01-01T08:00:00Z"}`) {
		t.Errorf("first flush sent %s", first)
	}
	*engine.books, *engine.markets, *engine.accounts = 0, 0, 0
	f.flush(t.Context())
	if *engine.books+*engine.markets+*engine.accounts != 0 {
		t.Error("the engine was asked although nothing changed")
	}
	for range 50 { // Many changes between two flushes cause one question.
		f.handle(t.Context(), tradeEvents())
	}
	r.take()
	f.flush(t.Context())
	if *engine.books != 1 || *engine.markets != 1 || *engine.accounts != 1 {
		t.Errorf("asked for %d books, %d tickers, %d accounts; want one of each", *engine.books, *engine.markets, *engine.accounts)
	}
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, `@`+ana.String()+` {"type":"account","account":{"available":"1.500000"`) {
		t.Errorf("no account in %s", sent)
	}
}

func TestFeed_IndexTicksRefreshThePrices(t *testing.T) {
	t.Parallel()
	f, r, engine := newTestFeed(t)
	f.flush(t.Context()) // The first one always sends the books too.
	*engine.books = 0
	f.handle(t.Context(), &exchangev1.Events{CommandOffset: 9, Events: []*exchangev1.Event{
		{Kind: &exchangev1.Event_PricesChanged{PricesChanged: &exchangev1.PricesChanged{Symbol: "BTC", IndexPrice: 1, MarkPrice: 1}}},
	}})
	r.take()
	f.flush(t.Context())
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, "ticker:BTC") || *engine.books != 0 {
		t.Errorf("sent %q and asked for %d books, want only the ticker", sent, *engine.books)
	}
}

func TestFeed_TriesAgainWhenTheEngineIsDown(t *testing.T) {
	t.Parallel()
	f, r, engine := newTestFeed(t)
	*engine.err = trading.ErrUnavailable
	f.flush(t.Context())
	*engine.err = nil
	f.flush(t.Context())
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, "book:BTC") {
		t.Errorf("the book was never sent: %s", sent)
	}
}

func TestFeed_KeepsOpenPositionsFresh(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	f.watch(ana.String())
	f.flush(t.Context())
	r.take()
	// The price has moved. That changes the profit of ana's position.
	f.refreshPositions()
	f.flush(t.Context())
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, "unrealized_pnl") {
		t.Errorf("sent %s, want the account again", sent)
	}
	r.watching = "" // Ana leaves.
	f.refreshPositions()
	f.flush(t.Context())
	if sent := r.take(); len(sent) != 0 {
		t.Errorf("sent %s to nobody", sent)
	}
}

func TestLive_KnowsItsChannels(t *testing.T) {
	t.Parallel()
	f, _, _ := newTestFeed(t)
	f.flush(t.Context())
	for channel, want := range map[string]bool{
		"book:BTC": true, "trades:BTC": true, "ticker:BTC": true, "candles:BTC:1m": true, "candles:BTC": false, "candles:BTC:2m": false, "candles:DOGE:1m": false, "book:BTC:1m": false, "book:DOGE": false, "BTC": false, "secret:BTC": false, "account:x": false,
	} {
		if got := f.isPublic(channel); got != want {
			t.Errorf("isPublic(%q) = %v, want %v", channel, got, want)
		}
	}
}

func TestFeed_RepeatedEventsCountOnce(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	var added []int64
	f.candles = fakeCandles{added: &added, moved: []candles.Candle{{Symbol: "BTC", Interval: "1m", Start: noon, Open: 1, High: 1, Low: 1, Close: 1, Volume: 1, Bought: 1}}}
	next, err := f.start(t.Context())
	if err != nil || next != 5 {
		t.Fatalf("start = %d, %v; want record 5", next, err)
	}
	// After a crash, the engine publishes some events again.
	for _, command := range []int64{4, 5, 5, 4, 6} {
		events := tradeEvents()
		events.CommandOffset = command
		f.handle(t.Context(), events)
	}
	bought := tradeEvents()
	bought.CommandOffset = 7
	for _, e := range bought.GetEvents() {
		if trade := e.GetTrade(); trade != nil {
			trade.TakerSide = exchangev1.Side_SIDE_BUY
		}
	}
	f.handle(t.Context(), bought)
	if want := []int64{600_005, 600_005, -600_005}; !slices.Equal(added, want) {
		t.Errorf("counted %v, want %v: two sales and one purchase", added, want)
	}
	r.take()
	f.flush(t.Context())
	want := `candles:BTC:1m {"time":"2026-01-02T12:00:00Z","open":"0.1","high":"0.1","low":"0.1","close":"0.1","volume":"0.001","buy_volume":"0.001"}`
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, want) {
		t.Errorf("sent %s\nwant %s", sent, want)
	}
}

func TestLogout_ChecksOpenConnections(t *testing.T) {
	t.Parallel()
	for path, body := range map[string]string{"/auth/logout": "", "/auth/password/reset": `{"token":"good","password":"a long password"}`} {
		checked := make(chan struct{}, 1)
		d := testDeps()
		d.SessionsChanged = func(context.Context) { checked <- struct{}{} }
		sendTo(d, "POST", "/api/v1"+path, body, withSession("good-token"))
		select {
		case <-checked:
		case <-time.After(time.Second):
			t.Errorf("%s: open connections weren't checked", path)
		}
	}
}
