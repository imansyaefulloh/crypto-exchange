package api

import (
	"strings"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

const paidFunding = `"symbol":"BTC","side":"short","quantity":"0.100","amount":"-0.600001","rate":"-0.000125","mark_price":"60000.5",`

func TestFunding_PaymentsOfAUser(t *testing.T) {
	t.Parallel()
	want := `{"items":[{"id":"8",` + paidFunding + `"created_at":"1970-01-01T00:00:00Z"}],"next":null}`
	if rec := send("GET", "/api/v1/funding", "", withSession("good-token")); strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("got %s\nwant %s", rec.Body, want)
	}
	if rec := send("GET", "/api/v1/funding", "", nil); rec.Code != 401 {
		t.Errorf("logged out: status = %d, want 401", rec.Code)
	}
}

func TestFunding_UnknownMarket(t *testing.T) {
	t.Parallel()
	d := testDeps()
	d.Trading = fakeTrading{err: trading.ErrMarket}
	if rec := sendTo(d, "GET", "/api/v1/markets/X/funding", "", nil); rec.Code != 404 {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestFunding_NoSettlementPlanned(t *testing.T) {
	t.Parallel()
	if e := newFundingEstimate(&exchangev1.Market{}); e.NextAt != nil || e.Rate != "0.000000" {
		t.Errorf("estimate = %+v", e)
	}
}

func TestFeed_UsersSeeTheirFunding(t *testing.T) {
	t.Parallel()
	f, r, _ := newTestFeed(t)
	f.handle(t.Context(), &exchangev1.Events{CommandOffset: 9, TimeMs: 1000, Events: []*exchangev1.Event{
		{Kind: &exchangev1.Event_FundingPaid{FundingPaid: &exchangev1.FundingPaid{
			UserId: ana.String(), Symbol: "BTC", Amount: -600_001, Size: -100, Rate: -125, MarkPrice: 600_005,
		}}},
	}})
	want := `{"type":"funding","funding":{` + paidFunding + `"created_at":"1970-01-01T00:00:01Z"}}`
	if sent := strings.Join(r.take(), "\n"); !strings.Contains(sent, want) {
		t.Errorf("sent %s\nwant %s", sent, want)
	}
}
