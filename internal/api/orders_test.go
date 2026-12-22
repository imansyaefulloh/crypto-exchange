package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

var orderID = uuid.MustParse("0190a5b0-0000-7000-8000-000000000001")

type fakeTrading struct {
	triggers *string // what was set last
	err      error
	// asked receives the last filter, when it isn't nil.
	asked *trading.OrderFilter
}

func (f fakeTrading) Place(context.Context, uuid.UUID, trading.NewOrder, string) (uuid.UUID, error) {
	return orderID, f.err
}
func (f fakeTrading) Cancel(context.Context, uuid.UUID, uuid.UUID) error { return f.err }
func (f fakeTrading) CancelAll(context.Context, uuid.UUID, string) error { return f.err }

func (f fakeTrading) SetTriggers(_ context.Context, _ uuid.UUID, symbol, takeProfit, stopLoss string) error {
	if f.triggers != nil {
		*f.triggers = symbol + " " + takeProfit + "/" + stopLoss
	}
	return f.err
}

func (f fakeTrading) Triggers(context.Context, uuid.UUID, string, uuid.UUID) ([]db.Trigger, error) {
	return []db.Trigger{{
		ID: orderID, Symbol: "BTC", Kind: "stop_loss", Price: 590_005, Status: "cancelled", Reason: "position_closed",
		CreatedAt: time.Unix(0, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC(),
	}}, f.err
}

func (f fakeTrading) FundingRates(context.Context, string) (*exchangev1.Market, []db.FundingRate, error) {
	return fakeMarket, []db.FundingRate{{Symbol: "BTC", SettledAt: time.Unix(0, 0).UTC(), Rate: 5000, MarkPrice: 600_005}}, f.err
}

func (f fakeTrading) FundingPayments(_ context.Context, _ uuid.UUID, _ string, before int64) ([]db.FundingPayment, error) {
	return []db.FundingPayment{{
		ID: min(before, 9) - 1, Symbol: "BTC", Amount: -600_001, Size: -100, Rate: -125, MarkPrice: 600_005, CreatedAt: time.Unix(0, 0).UTC(),
	}}, f.err
}

func (f fakeTrading) SetLeverage(context.Context, uuid.UUID, string, int64) error { return f.err }

var fakeMarket = &exchangev1.Market{
	Symbol: "BTC", PriceDecimals: 1, QtyDecimals: 3, MaxQty: 10_000, MaxLeverage: 50, DefaultLeverage: 10,
	Maintenance: 5000, MakerFee: 200, TakerFee: 500, IndexPrice: 600_000, MarkPrice: 600_005,
	FundingRate: -125, NextFundingMs: 28_800_000,
}

func (f fakeTrading) Markets(context.Context) ([]*exchangev1.Market, error) {
	return []*exchangev1.Market{fakeMarket}, f.err
}

func (f fakeTrading) Settings(context.Context) (map[string]*exchangev1.Market, error) {
	return map[string]*exchangev1.Market{"BTC": fakeMarket}, f.err
}

func (f fakeTrading) Book(context.Context, string) (*exchangev1.GetBookResponse, *exchangev1.Market, error) {
	return &exchangev1.GetBookResponse{Bids: []*exchangev1.BookLevel{{Price: 600_000, Qty: 1500}}}, fakeMarket, f.err
}

func (f fakeTrading) Orders(_ context.Context, _ uuid.UUID, filter trading.OrderFilter) ([]db.Order, error) {
	if f.asked != nil {
		*f.asked = filter
	}
	return []db.Order{{ID: orderID, Symbol: "BTC", Side: "buy", Type: "limit", Price: 600_005, Qty: 100, Filled: 1, Status: "open", CreatedAt: time.Unix(0, 0).UTC()}}, f.err
}

func (f fakeTrading) Fills(_ context.Context, _ uuid.UUID, _ string, before int64) ([]db.Fill, error) {
	rows := make([]db.Fill, trading.PageSize)
	for i := range rows {
		rows[i] = db.Fill{ID: min(before, 1000) - 1 - int64(i), Symbol: "BTC", Side: "sell", Role: "maker", Price: 600_005, Qty: 100, Fee: 3_000_000, RealizedPnl: -5}
	}
	if before < 1000 {
		rows = rows[:3]
	}
	return rows, f.err
}

func (f fakeTrading) Liquidations(context.Context, uuid.UUID, string, uuid.UUID) ([]db.Liquidation, error) {
	return []db.Liquidation{
		{ID: uuid.MustParse("01a29d4f-fb85-7000-8000-000000000002"), Symbol: "BTC", Size: 5},
		{
			ID: uuid.MustParse("01a29d4f-fb85-7000-8000-000000000001"), Symbol: "BTC", Size: -100, EntryCost: 6_000_000_000, Margin: 600_000_000,
			MarkPrice: 656_717, ClosedQty: 100, ClosedValue: 6_610_005_000, RealizedPnl: -610_005_000, Insured: 10_005_000, Finished: true,
		},
	}, f.err
}

func TestFills_List(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{
		"":            `"price":"60000.5","quantity":"0.100","fee":"3.000000","realized_pnl":"-0.000005","role":"maker"`,
		"?symbol=BTC": `"next":"950"`,
		"?before=950": `"next":null`,
		"?before=x":   "invalid_cursor",
	} {
		rec := send("GET", "/api/v1/fills"+query, "", withSession("good-token"))
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%q: got %s, want %s", query, rec.Body, want)
		}
	}
	if rec := send("GET", "/api/v1/fills", "", nil); rec.Code != 401 {
		t.Errorf("logged out: status = %d, want 401", rec.Code)
	}
}

func TestOrders_Responses(t *testing.T) {
	t.Parallel()
	const order = `{"symbol":"BTC","side":"buy","type":"limit","price":"60000","quantity":"0.1"}`
	one := "/orders/" + orderID.String()
	tests := []struct {
		name, method, path, body, token, key string
		err                                  error
		status                               int
		want                                 string
	}{
		{"placed", "POST", "/orders", order, "good-token", "k", nil, 202, `"id":"` + orderID.String()},
		{"no key", "POST", "/orders", order, "good-token", "", nil, 400, "idempotency_key_required"},
		{"logged out", "POST", "/orders", order, "", "k", nil, 401, "not_logged_in"},
		{"not verified", "POST", "/orders", order, "unverified", "k", nil, 403, "email_not_verified"},
		{"unknown field", "POST", "/orders", `{"sybmol":"BTC"}`, "good-token", "k", nil, 400, "invalid_json"},
		{"bad price", "POST", "/orders", order, "good-token", "k", trading.ErrPrice, 422, "invalid_price"},
		{"bad quantity", "POST", "/orders", order, "good-token", "k", trading.ErrQuantity, 422, "invalid_quantity"},
		{"bad market", "POST", "/orders", order, "good-token", "k", trading.ErrMarket, 404, "unknown_market"},
		{"bad side", "POST", "/orders", order, "good-token", "k", trading.ErrOrder, 422, "invalid_order"},
		{"key reused", "POST", "/orders", order, "good-token", "k", trading.ErrKeyReused, 422, "idempotency_key_reused"},
		{"engine down", "POST", "/orders", order, "good-token", "k", trading.ErrUnavailable, 503, "unavailable"},
		{"leverage", "PUT", "/markets/BTC/leverage", `{"leverage":5}`, "good-token", "", nil, 202, "pending"},
		{"leverage logged out", "PUT", "/markets/BTC/leverage", `{"leverage":5}`, "", "", nil, 401, "not_logged_in"},
		{"leverage not whole", "PUT", "/markets/BTC/leverage", `{"leverage":5.5}`, "good-token", "", nil, 400, "invalid_json"},
		{"leverage too high", "PUT", "/markets/BTC/leverage", `{"leverage":99}`, "good-token", "", trading.ErrLeverage, 422, "invalid_leverage"},
		{"leverage in use", "PUT", "/markets/BTC/leverage", `{"leverage":5}`, "good-token", "", trading.ErrLeverageInUse, 409, "leverage_in_use"},
		{"cancel", "DELETE", one, "", "good-token", "", nil, 202, "pending"},
		{"cancel nonsense", "DELETE", "/orders/abc", "", "good-token", "", nil, 404, "order_not_found"},
		{"cancel all", "DELETE", "/orders?symbol=BTC", "", "good-token", "", nil, 202, "pending"},
		{"cancel in no market", "DELETE", "/orders?symbol=X", "", "good-token", "", trading.ErrMarket, 404, "unknown_market"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := testDeps()
			d.Trading = fakeTrading{err: tt.err}
			rec := sendTo(d, tt.method, "/api/v1"+tt.path, tt.body, withKey(tt.token, tt.key))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d %s, want %d with %s", rec.Code, rec.Body, tt.status, tt.want)
			}
		})
	}
}

func TestOrders_HaveTheirOwnLimits(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		method, path string
		limiter      fakeLimiter
		want         int
	}{
		{"POST", "/orders", fakeLimiter{refuse: "order-user"}, 429},
		{"DELETE", "/orders", fakeLimiter{refuse: "cancel-user"}, 429},
		{"POST", "/orders", fakeLimiter{err: errors.New("redis is down")}, 503},
		{"DELETE", "/orders", fakeLimiter{err: errors.New("redis is down")}, 503},
	} {
		d := testDeps()
		d.Limiter = tt.limiter
		if rec := sendTo(d, tt.method, "/api/v1"+tt.path, "{}", withKey("good-token", "k")); rec.Code != tt.want {
			t.Errorf("%s with %+v: status = %d, want %d", tt.method, tt.limiter, rec.Code, tt.want)
		}
	}
}

func TestOrders_List(t *testing.T) {
	t.Parallel()
	var asked trading.OrderFilter
	d := testDeps()
	d.Trading = fakeTrading{asked: &asked}
	rec := sendTo(d, "GET", "/api/v1/orders?symbol=BTC&state=open&before="+orderID.String(), "", withSession("good-token"))
	if asked != (trading.OrderFilter{Symbol: "BTC", OpenOnly: true, Before: orderID}) {
		t.Errorf("filter = %+v", asked)
	}
	for _, want := range []string{`"price":"60000.5"`, `"quantity":"0.100"`, `"filled":"0.001"`, `"next":null`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("got %s, want %s", rec.Body, want)
		}
	}
	for _, query := range []string{"?before=abc", "?state=maybe"} {
		if rec := sendTo(d, "GET", "/api/v1/orders"+query, "", withSession("good-token")); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", query, rec.Code)
		}
	}
}

func TestMarkets_ArePublic(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/markets":             `"mark_price":"60000.5"`,
		"/markets/BTC/funding": `{"funding_rate":"-0.000125","next_funding_at":"1970-01-01T08:00:00Z","past":[{"rate":"0.005000","mark_price":"60000.5","settled_at":"1970-01-01T00:00:00Z"}]}`,
		"/markets/BTC/book":    `"bids":[["60000.0","1.500"]],"asks":[]`,
	} {
		rec := send("GET", "/api/v1"+path, "", nil)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: got %d %s, want %s", path, rec.Code, rec.Body, want)
		}
	}
	d := testDeps()
	d.Trading = fakeTrading{err: trading.ErrMarket}
	if rec := sendTo(d, "GET", "/api/v1/markets/X/book", "", nil); rec.Code != 404 {
		t.Errorf("unknown market: status = %d, want 404", rec.Code)
	}
}
