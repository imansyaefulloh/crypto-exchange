package engine

import (
	"testing"

	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

func liquidations(events []*exchangev1.Event) (found []*exchangev1.LiquidationChanged) {
	for _, ev := range events {
		if l := ev.GetLiquidationChanged(); l != nil {
			found = append(found, l)
		}
	}
	return found
}

// worked is one example from section 4.6 of the spec. "other" waits with an
// order at the price where the position gets closed.
type worked struct {
	name                      string
	victim                    string
	size                      int64
	index, price              int64
	pnl, fee, returned, funds fixed.USDT
}

func TestLiquidation_WorkedExamples(t *testing.T) {
	t.Parallel()
	for _, tt := range []worked{
		// Bought 0.1 BTC for 6,000 with a margin of 600.
		{"long at the liquidation price", "long", 100, 542_713, 542_713, -572_870_000, 27_130_000, 0, 27_130_000},
		{"long with a loss above the margin", "long", 100, 542_713, 539_000, -610_000_000, 0, 0, -10_000_000},
		{"long closed at a good price", "long", 100, 542_713, 545_000, -550_000_000, 27_250_000, 22_750_000, 27_250_000},
		// 6,600 / 0.1005 = 65,671.7 is the price of the short position.
		{"short at the liquidation price", "short", -100, 656_717, 656_717, -567_170_000, 32_830_000, 0, 32_830_000},
		{"short with a loss above the margin", "short", -100, 656_717, 661_000, -610_000_000, 0, 0, -10_000_000},
		{"short closed at a good price", "short", -100, 656_717, 655_000, -550_000_000, 32_750_000, 17_250_000, 32_750_000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := open(t)
			wallet, fund := h.e.Account(tt.victim).Available, h.e.House[ledgerInsurance]
			h.setMark(btc, fixed.Price(tt.price))
			side := buy
			if tt.size < 0 {
				side = sell
			}
			h.apply(limit("other", "o", btc, side, tt.price, 100))

			found := liquidations(h.apply(indexTick(indexPrice(btc, tt.index))))

			if len(found) != 2 {
				t.Fatalf("%d liquidation events, want a start and an end: %v", len(found), found)
			}
			want := &exchangev1.LiquidationChanged{
				LiquidationId: found[0].GetLiquidationId(), UserId: tt.victim, Symbol: btc, Size: tt.size,
				EntryCost: 6000 * usdt, Margin: 600 * usdt, MarkPrice: tt.index,
			}
			if !proto.Equal(found[0], want) {
				t.Errorf("start = %v\nwant    %v", found[0], want)
			}
			want.ClosedQty, want.ClosedValue, want.RealizedPnl = 100, tt.price*100*100, int64(tt.pnl)
			want.Fee, want.Returned, want.Insured, want.Finished = int64(tt.fee), int64(tt.returned), max(0, -int64(tt.funds)), true
			if !proto.Equal(found[1], want) {
				t.Errorf("end = %v\nwant  %v", found[1], want)
			}
			h.wantPosition(tt.victim, btc, position{})
			h.wantMoney(tt.victim, wallet+tt.returned, 0)
			if got := h.e.House[ledgerInsurance] - fund; got != tt.funds {
				t.Errorf("the fund changed by %s, want %s", got, tt.funds)
			}
		})
	}
}

func TestLiquidation_StartsExactlyAtTheLimit(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		victim     string
		safe, dead int64
	}{{"long", 542_714, 542_713}, {"short", 656_716, 656_717}} {
		h := open(t)
		if found := liquidations(h.apply(indexTick(indexPrice(btc, tt.safe)))); len(found) != 0 {
			t.Errorf("%s: liquidated at %d", tt.victim, tt.safe)
		}
		if found := liquidations(h.apply(indexTick(indexPrice(btc, tt.dead)))); len(found) != 1 || found[0].GetUserId() != tt.victim {
			t.Errorf("%s: not liquidated at %d: %v", tt.victim, tt.dead, found)
		}
	}
	// Exactly equal counts: 5,400 of value, a margin of 27, and 0.5% of 5,400.
	h := open(t)
	h.e.Accounts["long"].Holdings[btc].Position = position{Size: 100, EntryCost: 5400 * usdt, Margin: 27 * usdt}
	if found := liquidations(h.apply(indexTick(indexPrice(btc, 540_000)))); len(found) != 1 {
		t.Error("not liquidated when equity equals the maintenance margin")
	}
}

func TestLiquidation_WaitsForLiquidity(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.apply(limit("long", "mine", btc, sell, 640_000, 10))
	h.apply(limit("long", "elsewhere", eth, buy, 290_000, 10))
	wallet, fund := h.e.Account("long").Available, h.e.House[ledgerInsurance]
	h.setMark(btc, 540_000)
	h.apply(limit("other", "o1", btc, buy, 540_000, 40))
	h.apply(limit("other", "too low", btc, buy, 512_999, 60)) // More than 5% below the mark price.
	tick := indexTick(indexPrice(btc, 540_000))

	found := liquidations(h.apply(tick))
	if len(found) != 2 || found[1].GetClosedQty() != 40 || found[1].GetFinished() {
		t.Fatalf("events = %v, want 40 of 100 lots closed", found)
	}
	// The user's orders in this market are gone, but not the ones elsewhere.
	if h.e.Orders["mine"] != nil || h.e.Orders["elsewhere"] == nil {
		t.Error("the wrong orders were cancelled")
	}
	// Nothing is paid out before the end: 600 - 240 = 360 remain.
	h.wantPosition("long", btc, position{Size: 60, EntryCost: 3600 * usdt, Margin: 360 * usdt})

	h.want(h.apply(limit("long", "no1", btc, buy, 540_000, 1)), "no1", "REJECTED liquidation_in_progress")
	h.want(h.apply(reduceOnly(marketOrder("long", "no2", btc, sell, 60))), "no2", "REJECTED liquidation_in_progress")
	if found := liquidations(h.apply(tick)); len(found) != 0 {
		t.Errorf("nothing changed, but got %v", found)
	}
	h.e = restart(t, h.e) // A restart must not forget it.

	h.apply(limit("other", "o2", btc, buy, 535_000, 60))
	found = liquidations(h.apply(tick))
	if len(found) != 1 {
		t.Fatalf("events = %v, want the end", found)
	}
	// The second part loses 390, but only 360 are left. The fund pays 30.
	end := found[0]
	if !end.GetFinished() || end.GetClosedQty() != 100 || end.GetClosedValue() != (2160+3210)*usdt || end.GetRealizedPnl() != -630*usdt ||
		end.GetInsured() != 30*usdt || end.GetFee() != 0 || end.GetReturned() != 0 {
		t.Errorf("end = %v", end)
	}
	// The order at 64,000 has returned its margin of 64 and a fee of 0.32.
	h.wantMoney("long", wallet+64_320_000, 29_145_000)
	if got := fund - h.e.House[ledgerInsurance]; got != 30*usdt {
		t.Errorf("the fund paid %s, want 30", got)
	}
	// Afterwards, the user may trade again.
	h.want(h.apply(limit("long", "again", btc, buy, 535_000, 1)), "again", "OPEN")
}

func TestLiquidation_OnlyTheMakerPaysATradingFee(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.setMark(btc, 540_000)
	h.apply(limit("other", "o", btc, buy, 540_000, 100))
	for _, ev := range h.apply(indexTick(indexPrice(btc, 540_000))) {
		if trade := ev.GetTrade(); trade != nil {
			if trade.GetTaker().GetFee() != 0 || trade.GetMaker().GetFee() != 1_080_000 || trade.GetTaker().GetRealizedPnl() != -600*usdt {
				t.Errorf("trade = %v", trade)
			}
		}
		if o := ev.GetOrderChanged(); o != nil && o.GetUserId() == "long" {
			if o.GetReason() != reasonLiquidation || !o.GetReduceOnly() || o.GetStatus() != exchangev1.OrderStatus_ORDER_STATUS_FILLED {
				t.Errorf("order = %v", o)
			}
		}
	}
}

// The order that closes one position can make another one unsafe.
func TestLiquidation_CanCauseAnother(t *testing.T) {
	t.Parallel()
	h := newTraders(t, "long", "short", "buyer", "rich")
	h.apply(limit("short", "s", btc, sell, 600_000, 100))
	h.apply(limit("long", "l", btc, buy, 600_000, 100))
	h.apply(setLeverage("buyer", btc, 50))
	h.setMark(btc, 565_000)
	h.apply(limit("buyer", "b", btc, buy, 565_000, 100)) // Far too expensive after the crash.
	h.apply(limit("rich", "r", btc, buy, 530_000, 100))

	found := liquidations(h.apply(indexTick(indexPrice(btc, 541_000))))
	if len(found) != 4 || found[0].GetUserId() != "long" || found[2].GetUserId() != "buyer" || !found[3].GetFinished() {
		t.Fatalf("events = %v, want long and then buyer", found)
	}
	h.wantPosition("rich", btc, position{Size: 100, EntryCost: 5300 * usdt, Margin: 530 * usdt})
}

func TestLiquidation_FundMayGoNegative(t *testing.T) {
	t.Parallel()
	h := open(t)
	h.e.House[ledgerInsurance] = 5 * usdt
	h.setMark(btc, 539_000)
	h.apply(limit("other", "o", btc, buy, 539_000, 100))
	h.apply(indexTick(indexPrice(btc, 542_713)))
	if got := h.e.House[ledgerInsurance]; got != -5*usdt {
		t.Errorf("the fund has %s, want -5", got)
	}
}

func TestNewOrderID_SortsByTime(t *testing.T) {
	t.Parallel()
	e := New(testMarkets)
	e.Now = 1_797_935_594_373
	first, second := e.newOrderID(), e.newOrderID()
	e.Now += 100_000
	third := e.newOrderID()
	if first != "01a29d4f-fb85-7000-8000-000000000001" || second <= first || third <= second {
		t.Errorf("ids = %s, %s, %s", first, second, third)
	}
}
