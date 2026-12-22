package engine

import (
	"testing"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func quote(id string, side exchangev1.Side, price, qty int64) *exchangev1.Quote {
	return &exchangev1.Quote{OrderId: id, Side: side, Price: price, Qty: qty}
}

func replaceQuotes(user, symbol string, quotes ...*exchangev1.Quote) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_ReplaceQuotes{ReplaceQuotes: &exchangev1.ReplaceQuotes{Symbol: symbol, Quotes: quotes}}}
}

// wantBook compares the best prices, as price and quantity in turns.
func (h *harness) wantBook(symbol string, bids, asks []Level) {
	h.t.Helper()
	gotBids, gotAsks, _ := h.e.Book(symbol, 10)
	if len(gotBids) != len(bids) || len(gotAsks) != len(asks) {
		h.t.Fatalf("book = %v %v, want %v %v", gotBids, gotAsks, bids, asks)
	}
	for i := range bids {
		if gotBids[i] != bids[i] {
			h.t.Errorf("bid %d = %v, want %v", i, gotBids[i], bids[i])
		}
	}
	for i := range asks {
		if gotAsks[i] != asks[i] {
			h.t.Errorf("ask %d = %v, want %v", i, gotAsks[i], asks[i])
		}
	}
}

func TestReplaceQuotes_ReplacesOnlyItsOwnMarketAndUser(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "bot", "other")
	h.apply(limit("other", "theirs", btc, buy, 598_000, 7))
	h.apply(limit("bot", "elsewhere", eth, buy, 299_000, 1))
	h.apply(replaceQuotes("bot", btc, quote("b1", buy, 599_000, 1), quote("s1", sell, 601_000, 2)))
	events := h.apply(replaceQuotes("bot", btc, quote("b2", buy, 599_500, 3), quote("s2", sell, 601_500, 4)))

	h.want(events, "b1", "CANCELLED replaced")
	h.want(events, "s1", "CANCELLED replaced")
	h.want(events, "b2", "OPEN")
	h.want(events, "s2", "OPEN")
	h.wantBook(btc, []Level{{Price: 599_500, Qty: 3}, {Price: 598_000, Qty: 7}}, []Level{{Price: 601_500, Qty: 4}})
	h.wantBook(eth, []Level{{Price: 299_000, Qty: 1}}, nil)
	accounts := 0
	for _, ev := range events {
		if ev.GetAccountChanged() != nil {
			accounts++
		}
	}
	if accounts != 1 {
		t.Errorf("the account was sent %d times, want once", accounts)
	}
}

func TestReplaceQuotes_OneBadQuoteDoesNoHarm(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "bot")
	events := h.apply(replaceQuotes("bot", btc,
		quote("good", buy, 599_000, 1), quote("price", buy, -5, 1), quote("size", sell, 601_000, 1<<40), quote("fine", sell, 601_000, 1)))
	for id, want := range map[string]string{"good": "OPEN", "price": "REJECTED invalid_price", "size": "REJECTED invalid_quantity", "fine": "OPEN"} {
		h.want(events, id, want)
	}
	h.wantBook(btc, []Level{{Price: 599_000, Qty: 1}}, []Level{{Price: 601_000, Qty: 1}})
}

func TestReplaceQuotes_FreesTheOldMoneyFirst(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "bot")
	// Each of these needs more than half of the 10,000 USDT.
	const price, qty = 599_000, 1_000
	h.want(h.apply(replaceQuotes("bot", btc, quote("a", buy, price, qty))), "a", "OPEN")
	h.want(h.apply(replaceQuotes("bot", btc, quote("b", buy, price, qty))), "b", "OPEN")
}

func TestReplaceQuotes_NoQuotesMeansNoOrders(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "bot")
	h.apply(replaceQuotes("bot", btc, quote("a", buy, 599_000, 1)))
	h.apply(replaceQuotes("bot", btc))
	h.wantBook(btc, nil, nil)
	h.wantAvailable("bot", 10_000*fixed.USDTScale)
}

func TestReplaceQuotes_RefusesBadCommands(t *testing.T) {
	t.Parallel()
	for name, cmd := range map[string]*exchangev1.Command{
		"no user":        replaceQuotes("", btc, quote("x", buy, 599_000, 1)),
		"unknown market": replaceQuotes("bot", "DOGE", quote("x", buy, 599_000, 1)),
		"too many":       replaceQuotes("bot", btc, make([]*exchangev1.Quote, maxOpenOrders+1)...),
	} {
		h := newTraders(t, "bot")
		h.apply(limit("bot", "old", btc, buy, 598_000, 1))
		events := h.apply(cmd)
		if len(events) != 1 || events[0].GetCommandRejected() == nil {
			t.Errorf("%s: events = %v, want one rejection", name, events)
		}
		h.wantBook(btc, []Level{{Price: 598_000, Qty: 1}}, nil)
	}
}
