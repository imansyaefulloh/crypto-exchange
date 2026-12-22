package engine

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// checkRules checks everything that must be true after every command. balances
// is what the ledger would contain.
func checkRules(e *Engine, balances map[string]int64) error {
	var sum int64
	for _, b := range e.Balances() {
		sum += b.GetAmount()
		if balances[b.GetAccount()] != b.GetAmount() {
			return fmt.Errorf("%s: engine has %d, ledger %d", b.GetAccount(), b.GetAmount(), balances[b.GetAccount()])
		}
	}
	if sum != 0 {
		return fmt.Errorf("all money adds up to %d", sum)
	}

	sizes, unrealized, resting := map[string]fixed.Qty{}, fixed.USDT(0), 0
	for user, a := range e.Accounts {
		reserved := fixed.USDT(0)
		for symbol, h := range a.Holdings {
			p := h.Position
			if p.Margin < 0 || p.EntryCost < 0 || p.Size == 0 && p != (position{}) {
				return fmt.Errorf("%s has an impossible position in %s: %+v", user, symbol, p)
			}
			sizes[symbol] += p.Size
			unrealized += p.pnl(e.Markets[symbol].Mark)
			if h.Liquidation == nil && p.unsafe(e.Markets[symbol]) {
				return fmt.Errorf("%s has an unsafe position in %s: %+v", user, symbol, p)
			}
			if h.Liquidation != nil && (p.Size == 0 || len(h.orders) > 0) {
				return fmt.Errorf("the liquidation of %s in %s has position %+v and %d orders", user, symbol, p, len(h.orders))
			}
			if p.Size == 0 && (h.TakeProfit != nil || h.StopLoss != nil || h.Closing != "") {
				return fmt.Errorf("%s has triggers in %s without a position", user, symbol)
			}
			if h.Closing != "" && (h.TakeProfit != nil || h.StopLoss != nil) {
				return fmt.Errorf("%s has triggers in %s while the position is closing", user, symbol)
			}
			closing := fixed.Qty(0)
			for _, o := range h.orders {
				reserved += o.Reserved
				if o.ReduceOnly {
					closing += o.Remaining
					if o.Reserved != 0 || h.closable(o.Side) == 0 {
						return fmt.Errorf("reduce-only order %+v can't belong to position %+v", o, p)
					}
				}
			}
			if closing > p.abs() {
				return fmt.Errorf("%s could close %d lots, but has %d", user, closing, p.abs())
			}
			resting += len(h.orders)
		}
		if a.Available < 0 || a.InOrders != reserved {
			return fmt.Errorf("%s has %s available, and %s in orders that reserve %s", user, a.Available, a.InOrders, reserved)
		}
	}
	for symbol, size := range sizes {
		if size != 0 {
			return fmt.Errorf("%s: longs and shorts differ by %d", symbol, size)
		}
	}
	if clearing := e.House[ledgerClearing]; clearing != unrealized {
		return fmt.Errorf("clearing is %s, but unrealized profits are %s", clearing, unrealized)
	}

	if resting != len(e.Orders) {
		return fmt.Errorf("%d orders in accounts, %d in the index", resting, len(e.Orders))
	}
	for symbol, m := range e.Markets {
		if bid, ask := m.bids.bestPrice(), m.asks.bestPrice(); ask != 0 && bid >= ask {
			return fmt.Errorf("%s is crossed: bid %d, ask %d", symbol, bid, ask)
		}
		for _, side := range []*bookSide{&m.bids, &m.asks} {
			for _, l := range side.levels {
				total := fixed.Qty(0)
				for o := l.first; o != nil; o = o.next {
					total += o.Remaining
					resting--
				}
				if total != l.total || total <= 0 {
					return fmt.Errorf("%s: price %d has %d lots, its orders %d", symbol, l.price, l.total, total)
				}
			}
		}
	}
	if resting != 0 {
		return fmt.Errorf("%d orders are missing in the books", resting)
	}
	return nil
}

// randomCommand returns any command. Most of them make sense, so that a lot
// happens, and some don't.
func randomCommand(r *rand.Rand, e *Engine, i int) *exchangev1.Command {
	users := []string{"ana", "ben", "cat", "dan"}
	symbols := []string{btc, eth}
	user, symbol := users[r.IntN(len(users))], symbols[r.IntN(len(symbols))]
	id := fmt.Sprint(i)
	switch n := r.IntN(100); {
	case n < 5:
		return deposit(user, "d"+id, r.Int64N(5000*usdt))
	case n < 12:
		return cancel(user, fmt.Sprint(max(0, i-r.IntN(30))))
	case n < 14:
		return cancelAll(user, symbol)
	case n < 20:
		return setLeverage(user, symbol, r.Int64N(52))
	case n < 24:
		mark := int64(e.Markets[symbol].Mark)
		near := func() int64 { return r.Int64N(2) * (mark + (r.Int64N(41)-20)*mark/400) }
		return setTriggers(user, symbol, near(), near())
	case n < 34: // The price moves by up to 2%, and sometimes jumps by up to 20%.
		index, limit := int64(e.Markets[symbol].Index), int64(20)
		if n == 33 {
			limit = 200
		}
		// Without the pull to the start, the price would end near zero.
		if start := int64(e.Markets[symbol].cfg.IndexPrice); index < start/2 || index > start*2 {
			index = start
		}
		return indexTick(indexPrice(symbol, index+index*(r.Int64N(2*limit+1)-limit)/1000))
	}
	side := buy
	if r.IntN(2) == 0 {
		side = sell
	}
	mark := int64(e.Markets[symbol].Mark)
	// Few prices and small numbers, so that orders often meet.
	cmd := limit(user, id, symbol, side, mark+(r.Int64N(41)-20)*mark/1500, 1+r.Int64N(60))
	p := cmd.GetPlaceOrder()
	if r.IntN(4) == 0 {
		p.Type, p.Price = exchangev1.OrderType_ORDER_TYPE_MARKET, 0
	}
	p.ReduceOnly = r.IntN(4) == 0
	if !p.ReduceOnly && r.IntN(4) == 0 {
		distance := (3 + r.Int64N(20)) * mark / 400
		if side == sell {
			distance = -distance
		}
		p.TakeProfit, p.StopLoss = mark+distance, mark-distance
	}
	return cmd
}

// runRandom sends random commands to an engine and checks every rule after each
// one. A second engine is restarted from a snapshot now and then, and must
// still produce exactly the same events.
func runRandom(t *testing.T, seed uint64, commands int) (tradesSeen, liquidated, fired, paid int) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 0))
	// A settlement every 20 commands, so that it meets every other situation.
	often := slices.Clone(testMarkets)
	for i := range often {
		often[i].FundingEvery = 20_000
	}
	e, restarted := New(often), New(often)
	balances := map[string]int64{}
	for i := range commands {
		cmd := randomCommand(r, e, i)
		if i < 4 { // Everybody starts with some money.
			cmd = deposit([]string{"ana", "ben", "cat", "dan"}[i], fmt.Sprint("start", i), 20_000*usdt)
		}
		if r.IntN(20) == 0 {
			restarted = restart(t, restarted)
		}
		now := int64(1000 * i)
		events, again := e.Apply(cmd, int64(i), now), restarted.Apply(cmd, int64(i), now)
		if !proto.Equal(events, again) {
			t.Fatalf("seed %d, command %d (%v): a restarted engine decided differently:\n%v\n%v", seed, i, cmd, events, again)
		}
		checkLedger(t, events.GetEvents())
		for _, ev := range events.GetEvents() {
			for _, entry := range ev.GetMoneyMoved().GetEntries() {
				balances[entry.GetAccount()] += entry.GetAmount()
			}
			if ev.GetTrade() != nil {
				tradesSeen++
			}
			if ev.GetLiquidationChanged().GetFinished() {
				liquidated++
			}
			if ev.GetTriggerChanged().GetStatus() == exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED {
				fired++
			}
			if ev.GetFundingPaid() != nil {
				paid++
			}
		}
		if err := checkRules(e, balances); err != nil {
			t.Fatalf("seed %d, command %d (%v): %v", seed, i, cmd, err)
		}
	}
	first, err1 := e.Snapshot()
	second, err2 := restarted.Snapshot()
	if err1 != nil || err2 != nil || !bytes.Equal(first, second) {
		t.Fatalf("seed %d: the final snapshots differ (%v, %v)", seed, err1, err2)
	}
	return tradesSeen, liquidated, fired, paid
}

func restart(t *testing.T, e *Engine) *Engine {
	t.Helper()
	data, err := e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	var markets []Market
	for _, m := range e.Markets {
		markets = append(markets, *m.cfg)
	}
	e, err = Restore(markets, data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEngine_RandomCommandsKeepEveryRule(t *testing.T) {
	t.Parallel()
	trades, liquidated, fired, paid := 0, 0, 0, 0
	for seed := range uint64(40) {
		n, l, f, p := runRandom(t, seed, 500)
		trades, liquidated, fired, paid = trades+n, liquidated+l, fired+f, paid+p
	}
	if trades < 2000 || liquidated < 50 || fired < 30 || paid < 500 {
		t.Errorf("only %d trades, %d liquidations, %d triggers, and %d funding payments happened, so this test proves little", trades, liquidated, fired, paid)
	}
	t.Logf("%d trades, %d liquidations, %d triggers, %d funding payments", trades, liquidated, fired, paid)
}

func FuzzEngine(f *testing.F) {
	f.Add(uint64(1), uint16(300))
	f.Fuzz(func(t *testing.T, seed uint64, commands uint16) { runRandom(t, seed, int(commands%2000)) })
}
