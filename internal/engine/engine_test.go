package engine

import (
	"fmt"
	"math"
	"testing"

	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// harness numbers the commands, like Kafka does.
type harness struct {
	t      *testing.T
	e      *Engine
	offset int64
	now    int64
}

// testMarkets are the two real markets, in ticks and lots.
var testMarkets = []Market{
	{
		Symbol: btc, IndexPrice: 600_000, PriceDecimals: 1, QtyDecimals: 3, MaxQty: 10_000, MaxLeverage: 50, DefaultLeverage: 10,
		Maintenance: 5_000, MakerFee: 200, TakerFee: 500, LiquidationFee: 5_000, FundingEvery: eightHours,
	},
	{
		Symbol: eth, IndexPrice: 300_000, PriceDecimals: 2, QtyDecimals: 2, MaxQty: 20_000, MaxLeverage: 50, DefaultLeverage: 10,
		Maintenance: 5_000, MakerFee: 200, TakerFee: 500, LiquidationFee: 5_000, FundingEvery: eightHours,
	},
}

const (
	btc  = "BTCUSDT-PERP"
	eth  = "ETHUSDT-PERP"
	usdt = fixed.USDTScale
)

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, e: New(testMarkets), now: 1_000_000}
	h.apply(&exchangev1.Command{}) // The first command also fills the insurance fund.
	return h
}

// id returns a new order id.
func (h *harness) id() string { return fmt.Sprint("order ", h.offset) }

func (h *harness) apply(cmd *exchangev1.Command) []*exchangev1.Event {
	h.t.Helper()
	events := h.e.Apply(cmd, h.offset, h.now)
	if events.GetCommandOffset() != h.offset {
		h.t.Errorf("events belong to offset %d, want %d", events.GetCommandOffset(), h.offset)
	}
	h.offset++
	checkLedger(h.t, events.GetEvents())
	return events.GetEvents()
}

// checkLedger fails when a money movement creates or destroys money.
func checkLedger(t *testing.T, events []*exchangev1.Event) {
	t.Helper()
	for _, ev := range events {
		var sum int64
		for _, entry := range ev.GetMoneyMoved().GetEntries() {
			sum += entry.GetAmount()
		}
		if sum != 0 {
			t.Errorf("%s: entries add up to %d, want 0", ev.GetMoneyMoved().GetReason(), sum)
		}
	}
}

func deposit(user, id string, amount int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: user, Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: id, Amount: amount},
	}}
}

func rejection(events []*exchangev1.Event) string {
	if len(events) != 1 {
		return ""
	}
	return events[0].GetCommandRejected().GetReason()
}

func (h *harness) wantAvailable(user string, want fixed.USDT) {
	h.t.Helper()
	if got := h.e.Account(user).Available; got != want {
		h.t.Errorf("%s has %s available, want %s", user, got, want)
	}
}

func TestDeposit_AddsTheExactAmount(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	events := h.apply(deposit("ana", "d1", 1_000_000_001))
	h.apply(deposit("ana", "d2", 1))
	h.apply(deposit("ben", "d3", 7))

	h.wantAvailable("ana", 1_000_000_002)
	h.wantAvailable("ben", 7)
	want := []*exchangev1.Event{
		{Kind: &exchangev1.Event_DepositCompleted{DepositCompleted: &exchangev1.DepositCompleted{DepositId: "d1", UserId: "ana", Amount: 1_000_000_001}}},
		{Kind: &exchangev1.Event_MoneyMoved{MoneyMoved: &exchangev1.MoneyMoved{Reason: "deposit", Entries: []*exchangev1.LedgerEntry{
			{Account: "house:faucet", Amount: -1_000_000_001}, {Account: "user:ana:wallet", Amount: 1_000_000_001},
		}}}},
		{Kind: &exchangev1.Event_AccountChanged{AccountChanged: &exchangev1.AccountChanged{UserId: "ana", Available: 1_000_000_001}}},
	}
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d: %v", len(events), len(want), events)
	}
	for i := range want {
		if !proto.Equal(events[i], want[i]) {
			t.Errorf("event %d = %v, want %v", i, events[i], want[i])
		}
	}
}

func TestDeposit_RepeatedIDChangesNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d1", 5))

	if events := h.apply(deposit("ana", "d1", 5)); len(events) != 0 {
		t.Errorf("repeated deposit produced %v", events)
	}
	h.wantAvailable("ana", 5)
}

func TestDeposit_ForgetsOldIDs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d1", 5))
	h.now += depositMemoryMS + 1
	h.apply(deposit("ana", "d2", 5))
	if n := len(h.e.DepositIDs.until); n != 1 {
		t.Errorf("remembers %d ids, want 1: memory must not grow forever", n)
	}
}

func TestDeposit_RefusesBadAmounts(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("rich", "d0", maxBalance))
	for _, tt := range []struct {
		cmd  *exchangev1.Command
		want string
	}{
		{deposit("ana", "d1", 0), "invalid_amount"},
		{deposit("ana", "d2", -5), "invalid_amount"},
		{deposit("", "d3", 5), "invalid_command"},
		{deposit("ana", "", 5), "invalid_command"},
		{deposit("rich", "d4", 1), "invalid_amount"},
		{deposit("ana", "d5", math.MaxInt64), "invalid_amount"},
		{&exchangev1.Command{UserId: "ana"}, "invalid_command"},
	} {
		if got := rejection(h.apply(tt.cmd)); got != tt.want {
			t.Errorf("%v: rejected with %q, want %q", tt.cmd, got, tt.want)
		}
	}
	h.wantAvailable("ana", 0)
	h.wantAvailable("rich", maxBalance)
}

func TestApply_IgnoresOldCommandsAndKeepsTimeMovingForward(t *testing.T) {
	t.Parallel()
	e := New(testMarkets)
	e.Apply(deposit("ana", "d1", 5), 10, 2_000)

	if events := e.Apply(deposit("ana", "d2", 5), 10, 2_000); events != nil {
		t.Errorf("an old command produced %v", events)
	}
	if events := e.Apply(deposit("ana", "d3", 5), 11, 1_000); events.GetTimeMs() != 2_000 {
		t.Errorf("time = %d, want 2000: it must not move backwards", events.GetTimeMs())
	}
	if got := e.Account("ana").Available; got != 10 || e.Offset() != 11 {
		t.Errorf("available %d at offset %d, want 10 at 11", got, e.Offset())
	}
}
