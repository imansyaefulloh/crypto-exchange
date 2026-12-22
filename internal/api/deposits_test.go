package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/fixed"
)

type fakeAccounts struct{ err error }

func (f fakeAccounts) Deposit(_ context.Context, _ uuid.UUID, amount fixed.USDT, _ string) (db.Deposit, error) {
	return db.Deposit{Amount: int64(amount), Status: "pending"}, f.err
}

func (f fakeAccounts) Deposits(context.Context, uuid.UUID, uuid.UUID) ([]db.Deposit, error) {
	return []db.Deposit{{Amount: 5, Status: "completed"}}, f.err
}

func (f fakeAccounts) Balance(context.Context, uuid.UUID) (accounts.Balance, error) {
	return accounts.Balance{Available: 1_500_000, InOrders: 1, Positions: []*exchangev1.Position{
		{Symbol: "BTC", Size: -100, EntryPrice: 600_000, MarkPrice: 600_005, Margin: 600_000_000, UnrealizedPnl: -5, LiquidationPrice: 656_717, TakeProfit: 590_000, Closing: true, Leverage: 10},
		{Symbol: "BTC", Size: 1, Margin: 1},
	}, Markets: []*exchangev1.MarketUse{{Symbol: "BTC", Leverage: 20}}}, f.err
}

func (f fakeAccounts) Ledger(_ context.Context, _ uuid.UUID, before int64) ([]db.ListLedgerEntriesRow, error) {
	rows := make([]db.ListLedgerEntriesRow, accounts.PageSize)
	for i := range rows {
		rows[i] = db.ListLedgerEntriesRow{ID: min(before, 1000) - 1 - int64(i), Amount: -5, Reason: "deposit"}
	}
	if before < 1000 {
		rows = rows[:3]
	}
	return rows, f.err
}

func TestAccount_ShowsMoneyAsText(t *testing.T) {
	t.Parallel()
	rec := send("GET", "/api/v1/account", "", withSession("good-token"))
	for _, want := range []string{
		`{"available":"1.500000","in_orders":"0.000001","in_positions":"600.000001",`,
		`{"symbol":"BTC","side":"short","quantity":"0.100","entry_price":"60000.0","mark_price":"60000.5","margin":"600.000000",` +
			`"unrealized_pnl":"-0.000005","liquidation_price":"65671.7","leverage":10,"take_profit":"59000.0","stop_loss":null,"closing":true}`,
		`"side":"long","quantity":"0.001"`, `"liquidation_price":null`, `"leverage":{"BTC":20}`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("got %s, want %s", rec.Body, want)
		}
	}
	d := testDeps()
	d.Accounts = fakeAccounts{err: accounts.ErrUnavailable}
	if rec := sendTo(d, "GET", "/api/v1/account", "", withSession("good-token")); rec.Code != 503 {
		t.Errorf("status = %d without the engine, want 503", rec.Code)
	}
}

func TestDeposits_List(t *testing.T) {
	t.Parallel()
	rec := send("GET", "/api/v1/deposits", "", withSession("good-token"))
	if !strings.Contains(rec.Body.String(), `"amount":"0.000005","status":"completed"`) || !strings.Contains(rec.Body.String(), `"next":null`) {
		t.Errorf("got %s", rec.Body)
	}
}

func TestLedger_Pages(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{
		"": `"next":"950"`, "?before=950": `"next":null`, "?before=abc": "invalid_cursor",
	} {
		rec := send("GET", "/api/v1/ledger"+query, "", withSession("good-token"))
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%q: got %s, want %s", query, rec.Body, want)
		}
	}
}

func withKey(token, key string) func(*http.Request) {
	return func(r *http.Request) {
		withSession(token)(r)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
	}
}

func TestDeposit_Responses(t *testing.T) {
	t.Parallel()
	const good = `{"amount":"100.50"}`
	tests := []struct {
		name, body, token, key string
		err                    error
		status                 int
		want                   string
	}{
		{"accepted", good, "good-token", "k", nil, 202, `"amount":"100.500000"`},
		{"logged out", good, "", "k", nil, 401, "not_logged_in"},
		{"not verified", good, "unverified", "k", nil, 403, "email_not_verified"},
		{"no key", good, "good-token", "", nil, 400, "idempotency_key_required"},
		{"huge key", good, "good-token", strings.Repeat("k", 101), nil, 400, "idempotency_key_required"},
		{"not a number", `{"amount":"abc"}`, "good-token", "k", nil, 422, "invalid_amount"},
		{"JSON number", `{"amount":100.5}`, "good-token", "k", nil, 400, "invalid_json"},
		{"too much", good, "good-token", "k", accounts.ErrDepositAmount, 422, "invalid_amount"},
		{"daily limit", good, "good-token", "k", accounts.ErrDailyLimit, 422, "daily_limit"},
		{"other values", good, "good-token", "k", accounts.ErrKeyReused, 422, "idempotency_key_reused"},
		{"engine down", good, "good-token", "k", accounts.ErrUnavailable, 503, "unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := testDeps()
			d.Accounts = fakeAccounts{err: tt.err}
			rec := sendTo(d, "POST", "/api/v1/deposits", tt.body, withKey(tt.token, tt.key))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d %s, want %d with %s", rec.Code, rec.Body, tt.status, tt.want)
			}
		})
	}
}
