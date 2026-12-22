package engine

import (
	"fmt"
	"slices"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// newTraders returns an exchange where every trader has 10,000 USDT.
func newTraders(t *testing.T, users ...string) *harness {
	t.Helper()
	h := newHarness(t)
	for _, user := range users {
		h.apply(deposit(user, "deposit of "+user, 10_000*usdt))
	}
	return h
}

func (h *harness) wantPosition(user, symbol string, want position) {
	h.t.Helper()
	var got position
	if a := h.e.Accounts[user]; a != nil && a.Holdings[symbol] != nil {
		got = a.Holdings[symbol].Position
	}
	if got != want {
		h.t.Errorf("%s has position %+v, want %+v", user, got, want)
	}
}

// trades lists the trades as "quantity@price maker/taker".
func trades(events []*exchangev1.Event) []string {
	var got []string
	for _, ev := range events {
		if tr := ev.GetTrade(); tr != nil {
			got = append(got, fmt.Sprintf("%d@%d %s/%s", tr.GetQty(), tr.GetPrice(), tr.GetMaker().GetOrderId(), tr.GetTaker().GetOrderId()))
		}
	}
	return got
}

func TestMatch_OpensBothPositions(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "maker", "taker")
	h.apply(limit("maker", "m", btc, sell, 600_000, 100))

	// 0.1 BTC at 60,000 is 6,000 USDT. The taker offered 60,100, but the
	// resting order sets the price.
	events := h.apply(limit("taker", "t", btc, buy, 601_000, 100))

	if got := trades(events); !slices.Equal(got, []string{"100@600000 m/t"}) {
		t.Fatalf("trades = %v", got)
	}
	h.want(events, "m", "FILLED")
	h.want(events, "t", "FILLED")
	if got := h.e.MarketViews()[0].Last; got != 600_000 {
		t.Errorf("last price = %d, want 600000", got)
	}
	h.wantPosition("maker", btc, position{Size: -100, EntryCost: 6000 * usdt, Margin: 600 * usdt})
	h.wantPosition("taker", btc, position{Size: 100, EntryCost: 6000 * usdt, Margin: 600 * usdt})
	// Fees are 0.02% and 0.05%. What was reserved for 60,100 is back.
	h.wantMoney("maker", 9_398_800_000, 0)
	h.wantMoney("taker", 9_397_000_000, 0)
	if got := h.e.House[ledgerFees]; got != 4_200_000 {
		t.Errorf("fees collected = %s, want 4.2", got)
	}
}

func TestMatch_FillsSeveralLevelsInOrder(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "a", "b", "c", "taker")
	h.apply(limit("a", "worse", btc, sell, 600_100, 10))
	h.apply(limit("b", "first", btc, sell, 600_000, 10))
	h.apply(limit("c", "second", btc, sell, 600_000, 10))
	h.apply(limit("a", "too expensive", btc, sell, 600_300, 10))

	events := h.apply(limit("taker", "t", btc, buy, 600_200, 50))

	if got, want := trades(events), []string{"10@600000 first/t", "10@600000 second/t", "10@600100 worse/t"}; !slices.Equal(got, want) {
		t.Errorf("trades = %v, want %v", got, want)
	}
	h.want(events, "t", "PARTIALLY_FILLED")
	// The rest waits in the book: 20 lots at 60,020 are 1,200.40 USDT.
	if got, want := h.e.Account("taker").InOrders, fixed.USDT(120_040_000+600_200); got != want {
		t.Errorf("%s is reserved for the rest, want %s", got, want)
	}
	h.want(h.apply(limit("b", "x", btc, sell, 600_200, 5)), "t", "PARTIALLY_FILLED")
	h.want(h.apply(limit("b", "y", btc, sell, 600_200, 15)), "t", "FILLED")
	if got := h.e.Account("taker").InOrders; got != 0 {
		t.Errorf("%s stays reserved after the order is filled", got)
	}
}

func TestMatch_ASellCanFillAboveItsLimit(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "maker", "taker")
	h.apply(limit("maker", "m", btc, buy, 605_000, 100))
	h.apply(limit("taker", "t", btc, sell, 594_000, 100))
	// Margin 605 and a fee of 3.025: the reserve covered the better price.
	h.wantPosition("taker", btc, position{Size: -100, EntryCost: 6050 * usdt, Margin: 605 * usdt})
	h.wantMoney("taker", 9_391_975_000, 0)
}

func TestMatch_NeverTradesWithYourself(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana", "ben")
	h.apply(limit("ben", "b", btc, sell, 599_000, 5))
	h.apply(limit("ana", "mine", btc, sell, 600_000, 10))
	h.apply(limit("ben", "b2", btc, sell, 600_000, 10))

	events := h.apply(limit("ana", "t", btc, buy, 600_000, 20))

	if got := trades(events); !slices.Equal(got, []string{"5@599000 b/t"}) {
		t.Errorf("trades = %v", got)
	}
	h.want(events, "t", "CANCELLED self_trade")
	if h.e.Orders["mine"] == nil {
		t.Error("the resting order was removed")
	}
	if got, want := h.e.Account("ana").InOrders, h.e.Orders["mine"].Reserved; got != want {
		t.Errorf("%s is reserved, want only %s for the resting order", got, want)
	}
}

func TestMatch_ManySmallFillsNeverOverdraw(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "maker")
	// The reserve of this order is every last bit of the user's money.
	order := limit("poor", "p", eth, buy, 299_999, 9)
	h.apply(deposit("poor", "d", int64(reserveFor(h.e.Markets[eth].cfg, 299_999, 9, 10))))
	h.want(h.apply(order), "p", "OPEN")
	h.wantAvailable("poor", 0)
	for i := range 9 {
		h.apply(limit("maker", fmt.Sprint(i), eth, sell, 299_999, 1))
		if a := h.e.Account("poor"); a.Available < 0 || a.InOrders < 0 {
			t.Fatalf("after fill %d: available %s, in orders %s", i, a.Available, a.InOrders)
		}
	}
	if h.e.Account("poor").InOrders != 0 || h.e.Orders["p"] != nil {
		t.Error("the order isn't finished")
	}
}
