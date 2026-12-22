//go:build integration

package worker

import (
	"testing"
	"time"
	"uuid"

	"github.com/twmb/franz-go/pkg/kgo"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
	"crypto-exchange/internal/trading"
)

func TestSave_OrdersKeepTheirNewestState(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	ana, _ := depositRow(t, pool)
	ben, _ := depositRow(t, pool)
	first, second, rejected := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	change := func(id, user uuid.UUID, symbol string, status exchangev1.OrderStatus, reason string) *exchangev1.Event {
		return &exchangev1.Event{Kind: &exchangev1.Event_OrderChanged{OrderChanged: &exchangev1.OrderChanged{
			OrderId: id.String(), UserId: user.String(), Symbol: symbol, Side: exchangev1.Side_SIDE_BUY,
			Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Price: 5, Qty: 7, Status: status, Reason: reason, ReduceOnly: reason == "",
		}}}
	}
	const (
		open      = exchangev1.OrderStatus_ORDER_STATUS_OPEN
		cancelled = exchangev1.OrderStatus_ORDER_STATUS_CANCELLED
		refused   = exchangev1.OrderStatus_ORDER_STATUS_REJECTED
	)
	saver := newSaver(pool, "", platform.Topics{})
	for i, ev := range []*exchangev1.Event{
		change(first, ana, "BTC", open, ""),
		change(second, ana, "ETH", open, ""),
		change(uuid.NewV7(), ben, "BTC", open, ""),
		change(rejected, ana, "BTC", refused, "price_band"),
		change(first, ana, "BTC", cancelled, "cancelled_by_user"),
	} {
		events := &exchangev1.Events{CommandOffset: int64(i), Events: []*exchangev1.Event{ev}}
		if err := saver.save(t.Context(), []*kgo.Record{eventRecord(t, int64(i), events)}); err != nil {
			t.Fatal(err)
		}
	}

	s := trading.New(pool, nil, nil, nil)
	check := func(name string, f trading.OrderFilter, want ...string) {
		t.Helper()
		orders, err := s.Orders(t.Context(), ana, f)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, o := range orders {
			got = append(got, o.ID.String()+" "+o.Status+" "+o.Reason)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: got %q, want %q", name, got[i], want[i])
			}
		}
	}
	if orders, err := s.Orders(t.Context(), ana, trading.OrderFilter{Before: uuid.Max(), OpenOnly: true}); err != nil || !orders[0].ReduceOnly {
		t.Errorf("open order = %+v, %v; want a reduce-only order", orders, err)
	}
	c, o, r := first.String()+" cancelled cancelled_by_user", second.String()+" open ", rejected.String()+" rejected price_band"
	check("all", trading.OrderFilter{Before: uuid.Max()}, r, o, c)
	check("one market", trading.OrderFilter{Before: uuid.Max(), Symbol: "BTC"}, r, c)
	check("open", trading.OrderFilter{Before: uuid.Max(), OpenOnly: true}, o)
	check("next page", trading.OrderFilter{Before: second}, c)

	// An old change that arrives late must not reopen the order.
	late := &exchangev1.OrderChanged{OrderId: first.String(), UserId: ana.String(), Side: exchangev1.Side_SIDE_BUY, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT, Status: open}
	if err := saveOrder(t.Context(), db.New(pool), 0, time.Now(), late); err != nil {
		t.Fatal(err)
	}
	check("after a late change", trading.OrderFilter{Before: second}, c)
}
