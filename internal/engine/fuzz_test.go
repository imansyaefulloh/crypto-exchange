package engine

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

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

// botLife is the number of commands after which a new bot replaces the old one.
const botLife = 10_000

func botName(i int) string { return fmt.Sprint("bot", i/botLife) }

// randomCommand returns any command. Most of them make sense, so that a lot
// happens, and some don't.
func randomCommand(r *rand.Rand, e *Engine, i int) *exchangev1.Command {
	users := []string{"ana", "ben", "cat", "dan"}
	symbols := []string{btc, eth}
	user, symbol := users[r.IntN(len(users))], symbols[r.IntN(len(symbols))]
	id := fmt.Sprint(i)
	switch n := r.IntN(100); {
	case n < 5:
		amount := int64(5000 * usdt)
		if e.Account(user).Available > 5_000*usdt { // Rich users would never run out of money.
			amount /= 1000
		}
		return deposit(user, "d"+id, r.Int64N(amount))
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
	case n < 37: // Quotes around the mark price.
		// The bot is rich and careful, and a new one joins now and then.
		// Otherwise everyone would be in liquidation at the same time one day.
		// Then nobody would be left to trade with.
		size := int64(40)
		if r.IntN(3) > 0 {
			user, size = botName(i), 400
		}
		mark := int64(e.Markets[symbol].Mark)
		step := 1 + r.Int64N(max(1, mark/500))
		return replaceQuotes(user, symbol,
			quote(id+"-b1", buy, mark-step, 1+r.Int64N(size)), quote(id+"-b2", buy, mark-2*step, 1+r.Int64N(size)),
			quote(id+"-s1", sell, mark+step, 1+r.Int64N(size)), quote(id+"-s2", sell, mark+2*step, 1+r.Int64N(size)))
	}
	side := buy
	if r.IntN(2) == 0 {
		side = sell
	}
	mark := int64(e.Markets[symbol].Mark)
	// Few prices and small numbers, so that orders often meet.
	cmd := limit(user, id, symbol, side, mark+(r.Int64N(41)-20)*mark/1500, 1+r.Int64N(60))
	p := cmd.GetPlaceOrder()
	if r.IntN(25) == 0 {
		p.Qty *= 50
	}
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

// usage counts how often each feature was used. A random test proves nothing
// about a feature that it never reached.
type usage map[string]int

func (u usage) count(cmd *exchangev1.Command, events []*exchangev1.Event) {
	msg := cmd.ProtoReflect()
	u["command "+string(msg.WhichOneof(msg.Descriptor().Oneofs().Get(0)).Name())]++
	for _, ev := range events {
		switch kind := ev.GetKind().(type) {
		case *exchangev1.Event_CommandRejected:
			u["rejected "+kind.CommandRejected.GetReason()]++
		case *exchangev1.Event_OrderChanged:
			if reason := kind.OrderChanged.GetReason(); reason != "" {
				u["order ended: "+reason]++
			}
		case *exchangev1.Event_Trade:
			u["trade"]++
		case *exchangev1.Event_LiquidationChanged:
			l := kind.LiquidationChanged
			if !l.GetFinished() {
				u["liquidation in steps"]++
				continue
			}
			u["liquidation"]++
			if l.GetInsured() > 0 {
				u["liquidation paid by the insurance fund"]++
			}
		case *exchangev1.Event_TriggerChanged:
			if tr := kind.TriggerChanged; tr.GetStatus() == exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED {
				u["trigger "+tr.GetKind().String()]++
			}
		case *exchangev1.Event_FundingPaid:
			u["funding payment"]++
		}
	}
}

// check reports every feature that was used fewer than atLeast times.
func (u usage) check(t *testing.T, atLeast int) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(u)) {
		t.Logf("%9d  %s", u[name], name)
	}
	for _, name := range []string{
		"command deposit", "command place_order", "command cancel_order", "command cancel_all_orders", "command set_leverage",
		"command index_tick", "command replace_quotes", "command set_triggers",
		"trade", "liquidation", "liquidation in steps", "liquidation paid by the insurance fund", "funding payment",
		"trigger TRIGGER_KIND_TAKE_PROFIT", "trigger TRIGGER_KIND_STOP_LOSS",
		"order ended: " + reasonUser, "order ended: " + reasonReplaced, "order ended: " + reasonSelfTrade, "order ended: " + reasonNoLiquidity,
		"order ended: " + reasonReduceOnly, "order ended: " + reasonLiquidation, "order ended: " + reasonInsufficientMargin,
	} {
		if u[name] < atLeast {
			t.Errorf("%q happened only %d times, so this test proves little about it", name, u[name])
		}
	}
}

// runRandom sends random commands to an engine and checks every rule after each
// one. A second engine is restarted from a snapshot now and then, and must
// still produce exactly the same events.
func runRandom(t *testing.T, seed uint64, commands int) usage {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 0))
	// A settlement every 20 commands, so that it meets every other situation.
	often := slices.Clone(testMarkets)
	for i := range often {
		often[i].FundingEvery = 20_000
	}
	e, restarted := New(often), New(often)
	balances, seen := map[string]int64{}, usage{}
	for i := range commands {
		cmd := randomCommand(r, e, i)
		if i < 4 { // Everybody starts with some money.
			cmd = deposit([]string{"ana", "ben", "cat", "dan"}[i], fmt.Sprint("start", i), 20_000*usdt)
		}
		switch i % botLife {
		case 4:
			cmd = deposit(botName(i), fmt.Sprint("bot", i), 1_000_000*usdt)
		case 5:
			cmd = setLeverage(botName(i), btc, 1)
		case 6:
			cmd = setLeverage(botName(i), eth, 1)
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
		}
		seen.count(cmd, events.GetEvents())
		if err := checkRules(e, balances); err != nil {
			t.Fatalf("seed %d, command %d (%v): %v", seed, i, cmd, err)
		}
	}
	first, err1 := e.Snapshot()
	second, err2 := restarted.Snapshot()
	if err1 != nil || err2 != nil || !bytes.Equal(first, second) {
		t.Fatalf("seed %d: the final snapshots differ (%v, %v)", seed, err1, err2)
	}
	return seen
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
	total := usage{}
	for seed := range uint64(40) {
		for name, n := range runRandom(t, seed, 500) {
			total[name] += n
		}
	}
	total.check(t, 5)
}

// "make test-million" runs this. It takes too long for every change.
func TestEngine_AMillionRandomCommandsKeepEveryRule(t *testing.T) {
	t.Parallel()
	commands, _ := strconv.Atoi(os.Getenv("RANDOM_COMMANDS"))
	if commands == 0 {
		t.Skip("RANDOM_COMMANDS isn't set")
	}
	seed := uint64(time.Now().UnixNano())
	t.Logf("%d commands with seed %d", commands, seed)
	seen := runRandom(t, seed, commands)
	seen.check(t, commands/10_000)
	if seen["trade"] < commands/10 {
		t.Error("trading dried up, so most commands did nothing")
	}
}

func FuzzEngine(f *testing.F) {
	f.Add(uint64(1), uint16(300))
	f.Fuzz(func(t *testing.T, seed uint64, commands uint16) { runRandom(t, seed, int(commands%2000)) })
}
