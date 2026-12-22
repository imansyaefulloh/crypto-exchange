package api

import (
	"strings"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

const wantLiquidation = `{"id":"01a29d4f-fb85-7000-8000-000000000001","symbol":"BTC","side":"short","quantity":"0.100","entry_price":"60000.0",` +
	`"margin":"600.000000","mark_price":"65671.7","closed":"0.100","close_price":"66100.1","realized_pnl":"-610.005000","insured":"10.005000",` +
	`"fee":"0.000000","returned":"0.000000","finished":true,"created_at":`

func TestLiquidations_List(t *testing.T) {
	t.Parallel()
	rec := send("GET", "/api/v1/liquidations", "", withSession("good-token"))
	if !strings.Contains(rec.Body.String(), wantLiquidation) || !strings.Contains(rec.Body.String(), `"close_price":null`) {
		t.Errorf("got %s\nwant %s", rec.Body, wantLiquidation)
	}
	for path, want := range map[string]int{"/liquidations?before=x": 400, "/liquidations?before=01a29d4f-fb85-7000-8000-000000000001": 200} {
		if rec := send("GET", "/api/v1"+path, "", withSession("good-token")); rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
	}
	if rec := send("GET", "/api/v1/liquidations", "", nil); rec.Code != 401 {
		t.Errorf("logged out: status = %d, want 401", rec.Code)
	}
}

func TestFeed_UsersGetTheirLiquidations(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	news := func(user string) *exchangev1.Event {
		return &exchangev1.Event{Kind: &exchangev1.Event_LiquidationChanged{LiquidationChanged: &exchangev1.LiquidationChanged{
			LiquidationId: "01a29d4f-fb85-7000-8000-000000000001", UserId: user, Symbol: "BTC", Size: -100, EntryCost: 6_000_000_000, Margin: 600_000_000,
			MarkPrice: 656_717, ClosedQty: 100, ClosedValue: 6_610_005_000, RealizedPnl: -610_005_000, Insured: 10_005_000, Finished: true,
		}}}
	}
	f.handle(t.Context(), &exchangev1.Events{CommandOffset: 9, TimeMs: 1000, Events: []*exchangev1.Event{news(ana.String()), news(ben.String())}})
	sent := strings.Join(r.take(), "\n")
	if want := `@` + ana.String() + ` {"type":"liquidation","liquidation":` + wantLiquidation + `"1970-01-01T00:00:01Z"}}`; sent != want {
		t.Errorf("sent %s\nwant %s", sent, want)
	}
}
