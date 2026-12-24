package api

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/candles"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/trading"
)

const (
	// flushEvery limits how often a book or account is sent.
	flushEvery = 100 * time.Millisecond
	// positionsEvery is how often open positions get a new profit or loss.
	positionsEvery = time.Second
)

// publisher is the part of the WebSocket hub that the feed needs.
type publisher interface {
	Publish(channel string, value any)
	PublishState(channel string, value any)
	PublishAccount(userID string, value any)
	Watching(userID string) bool
}

// Feed tells connected users what happens in the engine.
//
// Trades and orders are sent directly from the engine's events. Books, prices,
// and balances can change hundreds of times per second. For those, an event
// only makes a note, and ten times per second we ask the engine for the current
// state of whatever has a note.
type Feed struct {
	log      *slog.Logger
	hub      publisher
	trading  tradingService
	accounts accountsService
	candles  candleService

	mu       sync.Mutex // protects everything below
	started  bool
	books    map[string]bool
	tickers  bool
	users    map[string]bool
	holders  map[string]bool // users with a position who are watching
	settings map[string]*exchangev1.Market
	// followers are bots that want to know when their account changes.
	followers map[string]chan struct{}

	// done is closed when Run ends.
	done chan struct{}

	lastCommand int64 // only used by the goroutine that handles events
}

func newFeed(log *slog.Logger, hub publisher, trading tradingService, accounts accountsService, candles candleService) *Feed {
	return &Feed{
		log: log, hub: hub, trading: trading, accounts: accounts, candles: candles, lastCommand: -1,
		followers: map[string]chan struct{}{}, done: make(chan struct{}),
		books: map[string]bool{}, tickers: true, users: map[string]bool{}, holders: map[string]bool{},
	}
}

// Run sends news until ctx is cancelled.
func (f *Feed) Run(ctx context.Context, brokers string, topics platform.Topics) error {
	defer close(f.done)
	next, ok := f.startWithRetries(ctx)
	if !ok {
		return nil
	}
	client, err := platform.NewKafka(brokers, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topics.Events: {0: kgo.NewOffset().At(next)}}))
	if err != nil {
		return err
	}
	defer client.Close()
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { return f.consume(ctx, client) })
	group.Go(func() error { return f.flushRegularly(ctx) })
	return group.Wait()
}

// start loads the candles and returns the first record they don't include.
func (f *Feed) start(ctx context.Context) (int64, error) {
	markets, err := f.trading.Settings(ctx)
	if err != nil {
		return 0, err
	}
	position, err := f.candles.Start(ctx, slices.Sorted(maps.Keys(markets)))
	if err != nil {
		return 0, err
	}
	f.lastCommand = position.Command
	return position.Record + 1, nil
}

// startWithRetries waits until the engine and the database answer. It returns
// false when ctx ended first.
func (f *Feed) startWithRetries(ctx context.Context) (int64, bool) {
	for {
		next, err := f.start(ctx)
		if err == nil {
			return next, true
		}
		f.log.WarnContext(ctx, "the live feed can't start yet, will retry", "error", err)
		select {
		case <-ctx.Done():
			return 0, false
		case <-time.After(time.Second):
		}
	}
}

func (f *Feed) consume(ctx context.Context, client *kgo.Client) error {
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(_ string, _ int32, err error) {
			f.log.WarnContext(ctx, "read events for the live feed", "error", err)
		})
		for _, record := range fetches.Records() {
			var events exchangev1.Events
			if err := proto.Unmarshal(record.Value, &events); err != nil {
				f.log.ErrorContext(ctx, "unreadable events", "offset", record.Offset, "error", err)
				continue
			}
			f.handle(ctx, &events)
		}
	}
}

func (f *Feed) flushRegularly(ctx context.Context) error {
	flush, positions := time.NewTicker(flushEvery), time.NewTicker(positionsEvery)
	defer flush.Stop()
	defer positions.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-positions.C:
			f.refreshPositions()
		case <-flush.C:
			f.flush(ctx)
		}
	}
}

// accountNews is a message in the account channel. Exactly one of the pointers
// is set.
type accountNews struct {
	Type        string           `json:"type"`
	Account     *accountBody     `json:"account,omitempty"`
	Order       *orderBody       `json:"order,omitempty"`
	Fill        *liveFillBody    `json:"fill,omitempty"`
	Liquidation *liquidationBody `json:"liquidation,omitempty"`
	Trigger     *triggerBody     `json:"trigger,omitempty"`
	Funding     *fundingBody     `json:"funding,omitempty"`
}

type liveFillBody struct {
	TradeID     string `json:"trade_id"`
	OrderID     string `json:"order_id"`
	Symbol      string `json:"symbol"`
	Side        string `json:"side"`
	Price       string `json:"price"`
	Quantity    string `json:"quantity"`
	Fee         string `json:"fee"`
	RealizedPnL string `json:"realized_pnl"`
	Role        string `json:"role"`
}

// handle passes on the events of one command.
func (f *Feed) handle(ctx context.Context, events *exchangev1.Events) {
	markets, err := f.trading.Settings(ctx)
	if err != nil {
		f.log.WarnContext(ctx, "no market settings for the live feed", "error", err)
		return
	}
	if events.GetCommandOffset() <= f.lastCommand {
		return // The engine repeats events after a crash.
	}
	f.lastCommand = events.GetCommandOffset()
	at := time.UnixMilli(events.GetTimeMs()).UTC()
	for _, ev := range events.GetEvents() {
		switch kind := ev.GetKind().(type) {
		case *exchangev1.Event_Trade:
			t := kind.Trade
			m := markets[t.GetSymbol()]
			f.hub.Publish("trades:"+t.GetSymbol(), newTradeBody(m, db.Trade{
				TradeID: t.GetTradeId(), Price: t.GetPrice(), Qty: t.GetQty(), TakerSide: trading.SideWord(t.GetTakerSide()), CreatedAt: at,
			}))
			for _, c := range f.candles.Add(t.GetSymbol(), t.GetPrice(), t.GetQty(), t.GetTakerSide() == exchangev1.Side_SIDE_BUY, at) {
				f.sendCandle(m, c)
			}
			f.sendFill(m, t, t.GetMaker(), "maker", trading.OtherSideWord(t.GetTakerSide()))
			f.sendFill(m, t, t.GetTaker(), "taker", trading.SideWord(t.GetTakerSide()))
			f.note(func() { f.books[t.GetSymbol()], f.tickers = true, true })
		case *exchangev1.Event_PricesChanged:
			f.note(func() { f.tickers = true })
		case *exchangev1.Event_OrderChanged:
			o := kind.OrderChanged
			f.note(func() { f.books[o.GetSymbol()] = true })
			f.sendOrder(markets[o.GetSymbol()], o, events.GetCommandOffset(), at)
		case *exchangev1.Event_LiquidationChanged:
			l := kind.LiquidationChanged
			f.sendLiquidation(markets[l.GetSymbol()], l, at)
		case *exchangev1.Event_TriggerChanged:
			f.watch(kind.TriggerChanged.GetUserId()) // The position shows its triggers.
			f.sendTrigger(markets[kind.TriggerChanged.GetSymbol()], kind.TriggerChanged, at)
		case *exchangev1.Event_FundingPaid:
			if p := kind.FundingPaid; f.hub.Watching(p.GetUserId()) {
				body := newFundingBody(markets[p.GetSymbol()], db.FundingPayment{
					Symbol: p.GetSymbol(), Amount: p.GetAmount(), Size: p.GetSize(), Rate: p.GetRate(), MarkPrice: p.GetMarkPrice(), CreatedAt: at,
				})
				f.hub.PublishAccount(p.GetUserId(), accountNews{Type: "funding", Funding: &body})
			}
		case *exchangev1.Event_AccountChanged:
			f.watch(kind.AccountChanged.GetUserId())
		case *exchangev1.Event_PositionChanged:
			f.watch(kind.PositionChanged.GetUserId())
		case *exchangev1.Event_LeverageChanged:
			f.watch(kind.LeverageChanged.GetUserId())
		}
	}
}

func (f *Feed) note(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// watch makes sure that a user gets their account with the next flush.
func (f *Feed) watch(userID string) {
	f.note(func() {
		f.users[userID] = true
		if changed := f.followers[userID]; changed != nil {
			select {
			case changed <- struct{}{}:
			default: // The follower hasn't read the last note yet. One is enough.
			}
		}
	})
}

// follow returns a channel that gets a note after changes to an account. Only
// the newest follower of an account gets them.
func (f *Feed) follow(userID string) (changed <-chan struct{}, stop func()) {
	ch := make(chan struct{}, 1)
	f.note(func() { f.followers[userID] = ch })
	return ch, func() {
		f.note(func() {
			if f.followers[userID] == ch {
				delete(f.followers, userID)
			}
		})
	}
}

func (f *Feed) sendFill(m *exchangev1.Market, t *exchangev1.Trade, fill *exchangev1.Fill, role, side string) {
	if !f.hub.Watching(fill.GetUserId()) {
		return
	}
	f.hub.PublishAccount(fill.GetUserId(), accountNews{Type: "fill", Fill: &liveFillBody{
		TradeID: strconv.FormatInt(t.GetTradeId(), 10), OrderID: fill.GetOrderId(), Symbol: t.GetSymbol(), Side: side,
		Price: priceText(m, t.GetPrice()), Quantity: qtyText(m, t.GetQty()), Fee: fixed.USDT(fill.GetFee()).String(),
		RealizedPnL: fixed.USDT(fill.GetRealizedPnl()).String(), Role: role,
	}})
}

func (f *Feed) sendOrder(m *exchangev1.Market, o *exchangev1.OrderChanged, offset int64, at time.Time) {
	if !f.hub.Watching(o.GetUserId()) {
		return
	}
	id, err := uuid.Parse(o.GetOrderId())
	if err != nil {
		return // Not an order from our API.
	}
	body := newOrderBody(m, db.Order{
		ID: id, Symbol: o.GetSymbol(), Side: trading.SideWord(o.GetSide()), Type: trading.TypeWord(o.GetType()),
		Price: o.GetPrice(), Qty: o.GetQty(), Filled: o.GetFilled(), Status: trading.StatusWord(o.GetStatus()),
		Reason: o.GetReason(), ReduceOnly: o.GetReduceOnly(), TakeProfit: o.GetTakeProfit(), StopLoss: o.GetStopLoss(), CommandOffset: offset, CreatedAt: at,
	})
	f.hub.PublishAccount(o.GetUserId(), accountNews{Type: "order", Order: &body})
}

func (f *Feed) sendLiquidation(m *exchangev1.Market, l *exchangev1.LiquidationChanged, at time.Time) {
	id, err := uuid.Parse(l.GetLiquidationId())
	if err != nil || !f.hub.Watching(l.GetUserId()) {
		return
	}
	body := newLiquidationBody(m, db.Liquidation{
		ID: id, Symbol: l.GetSymbol(), Size: l.GetSize(), EntryCost: l.GetEntryCost(), Margin: l.GetMargin(), MarkPrice: l.GetMarkPrice(),
		ClosedQty: l.GetClosedQty(), ClosedValue: l.GetClosedValue(), RealizedPnl: l.GetRealizedPnl(), Insured: l.GetInsured(),
		Fee: l.GetFee(), Returned: l.GetReturned(), Finished: l.GetFinished(), CreatedAt: at,
	})
	f.hub.PublishAccount(l.GetUserId(), accountNews{Type: "liquidation", Liquidation: &body})
}

func (f *Feed) sendTrigger(m *exchangev1.Market, t *exchangev1.TriggerChanged, at time.Time) {
	id, err := uuid.Parse(t.GetTriggerId())
	if err != nil || !f.hub.Watching(t.GetUserId()) {
		return
	}
	body := newTriggerBody(m, db.Trigger{
		ID: id, Symbol: t.GetSymbol(), Kind: trading.TriggerKindWord(t.GetKind()), Price: t.GetPrice(),
		Status: trading.TriggerStatusWord(t.GetStatus()), Reason: t.GetReason(), CreatedAt: at, UpdatedAt: at,
	})
	f.hub.PublishAccount(t.GetUserId(), accountNews{Type: "trigger", Trigger: &body})
}

// refreshPositions notes everyone who holds a position. Its profit depends on
// the price, which changes without any event for that user.
func (f *Feed) refreshPositions() {
	f.note(func() { maps.Copy(f.users, f.holders) })
}

// flush sends the current state of everything that has changed. When the engine
// doesn't answer, the notes stay for the next time.
func (f *Feed) flush(ctx context.Context) {
	f.mu.Lock()
	books, tickers, users := f.books, f.tickers, f.users
	f.books, f.tickers, f.users = map[string]bool{}, false, map[string]bool{}
	started := f.started
	f.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if tickers {
		markets, err := f.trading.Markets(ctx)
		if err != nil {
			f.failed(ctx, err, func() { f.tickers = true })
		}
		for _, m := range markets {
			f.hub.PublishState("ticker:"+m.GetSymbol(), newTickerBody(m))
			if !started { // Clients want to see a book even if nobody has traded yet.
				books[m.GetSymbol()] = true
			}
		}
		if err == nil && !started {
			f.note(func() {
				f.started, f.settings = true, map[string]*exchangev1.Market{}
				for _, m := range markets {
					f.settings[m.GetSymbol()] = m
				}
			})
		}
	}
	f.sendCandles(ctx)
	for _, symbol := range slices.Sorted(maps.Keys(books)) {
		book, m, err := f.trading.Book(ctx, symbol)
		if err != nil {
			f.failed(ctx, err, func() { f.books[symbol] = true })
			continue
		}
		f.hub.PublishState("book:"+symbol, newBookBody(m, book))
	}
	for _, user := range slices.Sorted(maps.Keys(users)) {
		f.sendAccount(ctx, user)
	}
}

func (f *Feed) sendCandles(ctx context.Context) {
	changed := f.candles.Changed()
	if len(changed) == 0 {
		return
	}
	markets, err := f.trading.Settings(ctx)
	if err != nil {
		return // The next trade changes these candles again.
	}
	for _, c := range changed {
		f.sendCandle(markets[c.Symbol], c)
	}
}

func (f *Feed) sendCandle(m *exchangev1.Market, c candles.Candle) {
	f.hub.PublishState("candles:"+c.Symbol+":"+c.Interval, newCandleBody(m, c))
}

func (f *Feed) sendAccount(ctx context.Context, user string) {
	id, err := uuid.Parse(user)
	if err != nil || !f.hub.Watching(user) {
		f.note(func() { delete(f.holders, user) })
		return
	}
	balance, err := f.accounts.Balance(ctx, id)
	if err == nil {
		var markets map[string]*exchangev1.Market
		if markets, err = f.trading.Settings(ctx); err == nil {
			body := newAccountBody(balance, markets)
			f.hub.PublishAccount(user, accountNews{Type: "account", Account: &body})
			f.note(func() {
				if len(body.Positions) > 0 {
					f.holders[user] = true
				} else {
					delete(f.holders, user)
				}
			})
			return
		}
	}
	f.failed(ctx, err, func() { f.users[user] = true })
}

func (f *Feed) failed(ctx context.Context, err error, keep func()) {
	f.log.WarnContext(ctx, "couldn't refresh the live feed", "error", err)
	f.note(keep)
}

// isPublic reports whether everyone may subscribe to a channel.
func (f *Feed) isPublic(channel string) bool {
	kind, symbol, _ := strings.Cut(channel, ":")
	ok := kind == "book" || kind == "trades" || kind == "ticker"
	if kind == "candles" {
		var interval string
		symbol, interval, _ = strings.Cut(symbol, ":")
		_, ok = candles.ParseInterval(interval)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return ok && f.settings[symbol] != nil
}
