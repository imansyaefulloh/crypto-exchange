package api

import (
	"strings"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

func TestTriggers_Responses(t *testing.T) {
	t.Parallel()
	const path = "/api/v1/positions/BTC/triggers"
	for _, tt := range []struct {
		name, method, body, token string
		err                       error
		status                    int
		want, set                 string
	}{
		{"both", "PUT", `{"take_profit":"61000","stop_loss":"59000"}`, "good-token", nil, 202, "pending", "BTC 61000/59000"},
		{"one", "PUT", `{"stop_loss":"59000"}`, "good-token", nil, 202, "pending", "BTC /59000"},
		{"remove", "DELETE", "", "good-token", nil, 202, "pending", "BTC /"},
		{"logged out", "PUT", `{}`, "", nil, 401, "not_logged_in", ""},
		{"unknown field", "PUT", `{"stoploss":"1"}`, "good-token", nil, 400, "invalid_json", ""},
		{"wrong side", "PUT", `{}`, "good-token", trading.ErrTrigger, 422, "invalid_trigger", "BTC /"},
		{"no position", "DELETE", "", "good-token", trading.ErrNoPosition, 409, "no_position", "BTC /"},
		{"closing", "PUT", `{}`, "good-token", trading.ErrClosing, 409, "position_closing", "BTC /"},
	} {
		var set string
		d := testDeps()
		d.Trading = fakeTrading{err: tt.err, triggers: &set}
		resp := sendTo(d, tt.method, path, tt.body, withSession(tt.token))
		if resp.Code != tt.status || !strings.Contains(resp.Body.String(), tt.want) || set != tt.set {
			t.Errorf("%s: got %d %s and set %q", tt.name, resp.Code, resp.Body, set)
		}
	}
}

func TestTriggers_List(t *testing.T) {
	t.Parallel()
	want := `{"items":[{"id":"` + orderID.String() + `","symbol":"BTC","kind":"stop_loss","price":"59000.5","status":"cancelled",` +
		`"reason":"position_closed","created_at":"1970-01-01T00:00:00Z","updated_at":"1970-01-01T00:00:01Z"}],"next":null}`
	if rec := send("GET", "/api/v1/triggers", "", withSession("good-token")); strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %s\nwant %s", rec.Body, want)
	}
}

func TestFeed_UsersGetTheirTriggers(t *testing.T) {
	t.Parallel()
	f, r, engine := newTestFeed(t)
	f.flush(t.Context())
	r.take()
	*engine.accounts = 0
	f.handle(t.Context(), &exchangev1.Events{CommandOffset: 9, TimeMs: 1000, Events: []*exchangev1.Event{
		{Kind: &exchangev1.Event_TriggerChanged{TriggerChanged: &exchangev1.TriggerChanged{
			TriggerId: orderID.String(), UserId: ana.String(), Symbol: "BTC", Kind: exchangev1.TriggerKind_TRIGGER_KIND_TAKE_PROFIT,
			Price: 610_000, Status: exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED,
		}}},
	}})
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, `{"type":"trigger","trigger":{"id":"`+orderID.String()+`","symbol":"BTC","kind":"take_profit","price":"61000.0","status":"triggered"`) {
		t.Errorf("sent %s", sent)
	}
	f.flush(t.Context())
	if *engine.accounts != 1 {
		t.Error("the position with its new triggers wasn't sent")
	}
}
