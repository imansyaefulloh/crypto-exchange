package engine

import (
	"slices"
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

func marketOrder(user, id, symbol string, side exchangev1.Side, qty int64) *exchangev1.Command {
	cmd := limit(user, id, symbol, side, 0, qty)
	cmd.GetPlaceOrder().Type = exchangev1.OrderType_ORDER_TYPE_MARKET
	return cmd
}

func TestMarketOrder_StopsAtThePriceBand(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "maker", "taker")
	h.apply(limit("maker", "a", btc, sell, 601_000, 10))
	h.apply(limit("maker", "b", btc, sell, 606_000, 10)) // Exactly 1% above mark.
	h.apply(limit("maker", "c", btc, sell, 606_001, 10))

	events := h.apply(marketOrder("taker", "t", btc, buy, 30))

	if got, want := trades(events), []string{"10@601000 a/t", "10@606000 b/t"}; !slices.Equal(got, want) {
		t.Errorf("trades = %v, want %v", got, want)
	}
	h.want(events, "t", "CANCELLED no_liquidity")
	if got := h.e.Account("taker").InOrders; got != 0 {
		t.Errorf("%s stays reserved", got)
	}
	if len(h.e.Orders) != 1 {
		t.Errorf("%d orders rest in the book, want only c", len(h.e.Orders))
	}
}

func TestMarketOrder_InAnEmptyBookCostsNothing(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "ana")
	h.want(h.apply(marketOrder("ana", "t", btc, sell, 30)), "t", "CANCELLED no_liquidity")
	h.wantMoney("ana", 10_000*usdt, 0)
}

func TestMarketOrder_ASellReservesForTheBestBid(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "maker")
	h.apply(limit("maker", "m", btc, buy, 605_000, 100))
	// The band allows a sell down to 59,400. At 60,500 the order needs a margin
	// of 605 and a fee of 3.025, so money for 59,400 isn't enough.
	h.apply(deposit("poor", "d", 608_024_999))
	h.want(h.apply(marketOrder("poor", "p1", btc, sell, 100)), "p1", "REJECTED insufficient_margin")
	h.apply(deposit("poor", "d2", 1))
	h.want(h.apply(marketOrder("poor", "p2", btc, sell, 100)), "p2", "FILLED")
	h.wantMoney("poor", 0, 0)
}
