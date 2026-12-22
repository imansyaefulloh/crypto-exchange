//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"google.golang.org/grpc"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/testkit"
	"crypto-exchange/internal/trading"
)

// quietEngine knows one market. It remembers whose account was asked for.
type quietEngine struct {
	exchangev1.EngineQueryServiceClient
	asked *[]string
}

func (quietEngine) GetMarkets(context.Context, *exchangev1.GetMarketsRequest, ...grpc.CallOption) (*exchangev1.GetMarketsResponse, error) {
	return &exchangev1.GetMarketsResponse{Markets: []*exchangev1.Market{fakeMarket}}, nil
}

func (q quietEngine) GetAccount(_ context.Context, r *exchangev1.GetAccountRequest, _ ...grpc.CallOption) (*exchangev1.GetAccountResponse, error) {
	*q.asked = append(*q.asked, r.GetUserId())
	return &exchangev1.GetAccountResponse{Positions: []*exchangev1.Position{{Symbol: "BTC", Size: 1, MarkPrice: 600_000}}}, nil
}

// This test uses the real services and the real database: Ana has one row of
// everything, and Ben tries to reach it.
func TestUsers_CantReachEachOther(t *testing.T) {
	t.Parallel()
	pool, rdb := testkit.Postgres(t), testkit.Redis(t)
	var asked []string
	var sent []*exchangev1.Command
	publish := func(_ context.Context, cmd *exchangev1.Command) error {
		sent = append(sent, cmd)
		return nil
	}
	d := testDeps()
	d.Identity = identity.New(pool, rdb)
	d.Accounts = accounts.New(pool, publish, quietEngine{asked: &asked})
	d.Trading = trading.New(pool, rdb, publish, quietEngine{asked: &asked})

	users, sessions := map[string]string{}, map[string]func(*http.Request){}
	for _, name := range []string{"ana", "ben"} {
		login := `{"email":"` + name + `@example.com","password":"a long password"}`
		sendTo(d, "POST", "/api/v1/auth/register", login, nil)
		var id string
		if err := pool.QueryRow(t.Context(), `UPDATE users SET verified_at = now() WHERE email = $1 RETURNING id`, name+"@example.com").Scan(&id); err != nil {
			t.Fatal(err)
		}
		cookies := sendTo(d, "POST", "/api/v1/auth/login", login, nil).Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("%s can't log in", name)
		}
		users[name], sessions[name] = id, withSession(cookies[0].Value)
	}
	giveOneOfEverything(t, db.New(pool), uuid.MustParse(users["ana"]))

	for _, path := range []string{"/orders", "/orders?state=open", "/fills", "/triggers", "/funding", "/liquidations", "/deposits", "/ledger"} {
		for name, want := range map[string]int{"ana": 1, "ben": 0} {
			rec := sendTo(d, "GET", "/api/v1"+path, "", sessions[name])
			var page struct{ Items []json.RawMessage }
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 || len(page.Items) != want {
				t.Errorf("%s reads %s: status %d, %d rows, want %d; error %v", name, path, rec.Code, len(page.Items), want, err)
			}
		}
	}

	// Whatever Ben sends, even with Ana's order or id in it, it is about Ben. The
	// engine refuses to cancel an order of somebody else.
	sent, asked = nil, nil
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/account", ""},
		{"POST", "/deposits", `{"amount":"5"}`},
		{"POST", "/orders", `{"symbol":"BTC","side":"buy","type":"market","quantity":"0.1"}`},
		{"DELETE", "/orders/" + orderID.String(), ""},
		{"DELETE", "/orders?user_id=" + users["ana"], ""},
		{"PUT", "/positions/BTC/triggers", `{"stop_loss":"50000"}`},
		{"DELETE", "/positions/BTC/triggers", ""},
	} {
		rec := sendTo(d, r.method, "/api/v1"+r.path, r.body, func(req *http.Request) {
			sessions["ben"](req)
			req.Header.Set("Idempotency-Key", "key")
			req.Header.Set("X-User-Id", users["ana"])
		})
		if rec.Code >= 300 {
			t.Errorf("%s %s: status %d %s", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if len(sent) != 6 || len(asked) == 0 {
		t.Errorf("%d commands and %d questions reached the engine, want 6 and some", len(sent), len(asked))
	}
	for _, cmd := range sent {
		if cmd.GetUserId() != users["ben"] {
			t.Errorf("a request of ben became a command of %s: %v", cmd.GetUserId(), cmd)
		}
	}
	if all := strings.Join(asked, " "); strings.Contains(all, users["ana"]) {
		t.Error("a request of ben asked for the account of ana")
	}

	for name, want := range map[string]int{"ana": 403, "ben": 403} {
		if rec := sendTo(d, "GET", "/api/v1/admin/status", "", sessions[name]); rec.Code != want {
			t.Errorf("%s opens the simulation control: status %d, want %d", name, rec.Code, want)
		}
	}
}

func giveOneOfEverything(t *testing.T, q *db.Queries, user uuid.UUID) {
	t.Helper()
	ctx, at := t.Context(), time.Now()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := q.CreateDeposit(ctx, db.CreateDepositParams{UserID: user, IdempotencyKey: "k", Amount: 100})
	check(err)
	check(q.SaveOrder(ctx, db.SaveOrderParams{ID: orderID, UserID: user, Symbol: "BTC", Side: "buy", Type: "limit", Price: 1, Qty: 1, Status: "open", At: at}))
	check(q.SaveFill(ctx, db.SaveFillParams{OrderID: orderID, UserID: user, Symbol: "BTC", TradeID: 1, Side: "buy", Role: "maker", Price: 1, Qty: 1, CreatedAt: at}))
	check(q.SaveTrigger(ctx, db.SaveTriggerParams{ID: orderID, UserID: user, Symbol: "BTC", Kind: "stop_loss", Price: 1, Status: "active", At: at}))
	check(q.SaveFundingPayment(ctx, db.SaveFundingPaymentParams{UserID: user, Symbol: "BTC", Amount: 1, Size: 1, Rate: 1, MarkPrice: 1, CreatedAt: at}))
	check(q.SaveLiquidation(ctx, db.SaveLiquidationParams{ID: orderID, UserID: user, Symbol: "BTC", Size: 1, CreatedAt: at}))
	check(ledger.Record(ctx, q, 1, 0, at, &exchangev1.MoneyMoved{Reason: "deposit", Entries: []*exchangev1.LedgerEntry{
		{Account: "house:faucet", Amount: -100}, {Account: "user:" + user.String() + ":wallet", Amount: 100},
	}}))
}
