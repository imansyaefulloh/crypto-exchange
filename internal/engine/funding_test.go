package engine

import (
	"fmt"
	"slices"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// funded lists payments as "long -0.600000".
func funded(events []*exchangev1.Event) []string {
	var got []string
	for _, ev := range events {
		if p := ev.GetFundingPaid(); p != nil {
			got = append(got, fmt.Sprint(p.GetUserId(), " ", fixed.USDT(p.GetAmount())))
		}
	}
	return got
}

func settlements(events []*exchangev1.Event) (all []*exchangev1.FundingSettled) {
	for _, ev := range events {
		if s := ev.GetFundingSettled(); s != nil {
			all = append(all, s)
		}
	}
	return all
}

func (h *harness) wantFunded(events []*exchangev1.Event, want ...string) {
	h.t.Helper()
	if got := funded(events); !slices.Equal(got, want) {
		h.t.Errorf("payments = %q, want %q", got, want)
	}
}

// settleAt moves the time to the settlement with this rate.
func (h *harness) settleAt(price int64, rate fixed.PPM) []*exchangev1.Event {
	h.t.Helper()
	h.tick(price)
	m := h.e.Markets[btc]
	// Without orders in the book, this average leads to exactly this rate.
	premium := int64(rate) + 500
	if rate < 0 {
		premium = int64(rate) - 500
	}
	m.PremiumSum, m.PremiumCount = premium*1000*1_000_000, 999_999 // The next tick adds one.
	h.now = m.FundingAt
	return h.tick(price)
}

func TestFunding_TheExampleInTheSpec(t *testing.T) {
	t.Parallel()
	h := open(t) // 0.1 BTC on each side at 60,000
	insurance := h.e.House[ledgerInsurance]
	h.tick(600_000)
	h.now = eightHours - 1
	if events := h.tick(600_000); len(events) != 1 {
		t.Errorf("one millisecond too early: %v", events)
	}
	h.now = eightHours

	events := h.tick(600_000) // An empty book means 0.01%.

	h.wantFunded(events, "long -0.600000", "short 0.600000")
	h.wantPosition("long", btc, position{Size: 100, EntryCost: 6000 * usdt, Margin: 600*usdt - 600_000})
	h.wantPosition("short", btc, position{Size: -100, EntryCost: 6000 * usdt, Margin: 600*usdt + 600_000})
	if s := settlements(events); len(s) != 1 || s[0].GetRate() != 100 || s[0].GetMarkPrice() != 600_000 {
		t.Errorf("settlements = %v", s)
	}
	if h.e.House[ledgerInsurance] != insurance {
		t.Error("the insurance fund changed, but nothing had to be rounded")
	}
	if got := h.e.Markets[btc].FundingAt; got != 2*eightHours {
		t.Errorf("next settlement at %d", got)
	}
	h.now++
	if events := h.tick(600_000); len(events) != 1 {
		t.Errorf("it settled twice: %v", events)
	}
}

func TestFunding_NegativeRateReversesIt(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.wantFunded(h.settleAt(600_000, -5_000), "long 30.000000", "short -30.000000")
}

func TestFunding_RoundingGoesToTheInsuranceFund(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben", "cat")
	h.apply(limit("ana", "a", btc, sell, 600_000, 3))
	h.apply(limit("ben", "b", btc, buy, 600_000, 1))
	h.apply(limit("cat", "c", btc, buy, 600_000, 2))
	insurance := h.e.House[ledgerInsurance]
	// 0.001 BTC × 60,000.1 = 60.0001 USDT, and 0.01% of it is 0.00600001.
	events := h.settleAt(600_001, 100)
	h.wantFunded(events, "ana 0.018000", "ben -0.006001", "cat -0.012001")
	if got := h.e.House[ledgerInsurance] - insurance; got != 2 {
		t.Errorf("the fund got %d millionths, want 2", got)
	}
}

func TestFunding_AMissedSettlementRunsOnce(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.tick(600_000)
	h.e = restart(t, h.e)
	h.now = 3*eightHours + 5000 // The system was down for a day.
	events := h.tick(600_000)
	h.wantFunded(events, "long -0.600000", "short 0.600000")
	if got := h.e.Markets[btc].FundingAt; got != 4*eightHours {
		t.Errorf("next settlement at %d, want %d", got, 4*eightHours)
	}
	h.now += 500
	h.wantFunded(h.tick(600_000))
}

func TestFunding_StartsANewAverage(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.settleAt(600_000, 5_000)
	h.tick(600_000)
	if got := h.e.Markets[btc].fundingRate(); got != 100 {
		t.Errorf("rate = %d, want only the new period", got)
	}
}

func TestFunding_AShorterIntervalStartsAtOnce(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.tick(600_000)
	h.e.Markets[btc].cfg.FundingEvery = 60_000
	h.now = 1_100_000
	h.wantFunded(h.tick(600_000))
	if got := h.e.Markets[btc].FundingAt; got != 1_140_000 {
		t.Errorf("next settlement at %d", got)
	}
}

// At 50x, 0.5% funding can be more than the margin that is left.
func TestFunding_TheFundCoversWhatTheMarginCannot(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "long", "short", "other")
	h.apply(setLeverage("long", btc, 50))
	h.apply(limit("short", "s", btc, sell, 600_000, 100))
	h.apply(limit("long", "l", btc, buy, 600_000, 100))
	h.e.Accounts["long"].Holdings[btc].Position.Margin = 10 * usdt // 110 less than before
	h.e.Accounts["long"].Available += 110 * usdt
	insurance := h.e.House[ledgerInsurance]
	h.apply(limit("other", "o", btc, buy, 595_000, 100)) // buys what is liquidated

	h.tick(620_000) // The long position is far from its liquidation.
	events := h.settleAt(620_000, 5_000)

	h.wantFunded(events, "long -10.000000", "short 31.000000")
	if got := h.e.House[ledgerInsurance] - insurance; got != -21*usdt {
		t.Errorf("the fund changed by %s, want -21", got)
	}
}

func TestFunding_CanCauseALiquidation(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("other", "o", btc, buy, 543_000, 100))
	// Equity is 32 USDT, and 27.16 are needed.
	h.tick(543_200)
	h.e.Markets[btc].Basis = 0
	if h.e.Account("long").Positions[0].Closing {
		t.Fatal("the liquidation came too early")
	}
	events := h.settleAt(543_200, 5_000)
	h.wantFunded(events, "long -27.160000", "short 27.160000")
	if found := liquidations(events); len(found) != 2 || !found[1].GetFinished() {
		t.Errorf("liquidations = %v", found)
	}
	h.wantPosition("long", btc, position{})
}

// A liquidation that isn't finished still pays. Its record must stay complete.
func TestFunding_DuringALiquidation(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("other", "o1", btc, buy, 540_000, 30))
	h.tick(541_000)
	h.settleAt(541_000, 100)
	h.apply(limit("other", "o2", btc, buy, 540_000, 70))
	found := liquidations(h.tick(541_000))
	l := found[len(found)-1]
	if !l.GetFinished() || l.GetMargin()+l.GetRealizedPnl()+l.GetInsured()-l.GetFee() != l.GetReturned() {
		t.Errorf("the record doesn't add up: %v", l)
	}
}
