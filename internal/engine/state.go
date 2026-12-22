package engine

import (
	"maps"
	"slices"
	"strings"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// state is the memory of the engine. The fields are exported only so that the
// json package can save them.
type state struct {
	LastCommand int64               `json:"last_command"` // its position in Kafka
	Now         int64               `json:"now"`          // its time, in milliseconds since 1970
	Accounts    map[string]*account `json:"accounts"`
	// DepositIDs are the deposits of the last day.
	DepositIDs recentIDs `json:"deposit_ids"`
	// House holds the balances of the exchange's own ledger accounts.
	House map[string]fixed.USDT `json:"house"`
	// Markets holds one entry per symbol.
	Markets map[string]*market `json:"markets"`
	// Orders finds every resting order by its id.
	Orders openOrders `json:"orders"`
	// OrderIDs are the orders of the last ten minutes, finished or not.
	OrderIDs recentIDs `json:"order_ids"`
	// OwnIDs counts the ids that the engine itself has made.
	// Its saved name is older, and changing it would make snapshots unreadable.
	OwnIDs int64 `json:"own_orders"`
	// OrderSeq counts the orders, so that each one has its own number. The
	// number of the command isn't enough, because one command can place many.
	OrderSeq int64 `json:"order_seq"`
}

func newState() state {
	return state{
		LastCommand: -1, Accounts: map[string]*account{}, DepositIDs: newRecentIDs(), House: map[string]fixed.USDT{},
		Markets: map[string]*market{}, Orders: openOrders{}, OrderIDs: newRecentIDs(),
	}
}

// account is the money of one user that isn't part of a position.
type account struct {
	Available fixed.USDT `json:"available"` // can be used now
	InOrders  fixed.USDT `json:"in_orders"` // reserved for open orders
	// Holdings holds one entry for each market that the user has used.
	Holdings map[string]*holding `json:"holdings,omitempty"`
}

// holding is what one user has in one market.
type holding struct {
	Leverage int64    `json:"leverage"`
	Position position `json:"position"`
	// Liquidation is set while the position is being closed by force.
	Liquidation *liquidation `json:"liquidation,omitempty"`
	// Both are nil when the user hasn't set them.
	TakeProfit *trigger `json:"take_profit,omitempty"`
	StopLoss   *trigger `json:"stop_loss,omitempty"`
	// Closing is set after one of them was reached, until the position is gone.
	Closing string `json:"closing,omitempty"`

	orders []*order // resting, oldest first
}

// AccountView is a copy of an account, safe to keep.
type AccountView struct {
	Available fixed.USDT
	InOrders  fixed.USDT
	// Positions are sorted by market.
	Positions []PositionView
	Uses      []MarketUse
}

// Account returns the money of a user. Unknown users have none.
func (e *Engine) Account(userID string) AccountView {
	a, ok := e.Accounts[userID]
	if !ok {
		return AccountView{}
	}
	return AccountView{Available: a.Available, InOrders: a.InOrders, Positions: e.positionViews(a), Uses: marketUses(a)}
}

// Balances returns what every ledger account should contain now, sorted by
// name. The worker compares it with the real ledger.
func (e *Engine) Balances() []*exchangev1.LedgerEntry {
	balances := map[string]fixed.USDT{}
	maps.Copy(balances, e.House)
	for userID, a := range e.Accounts {
		balances[ledgerWallet(userID)] = a.Available + a.InOrders
		for symbol, h := range a.Holdings {
			balances[ledgerMargin(userID, symbol)] = h.Position.Margin
		}
	}
	entries := make([]*exchangev1.LedgerEntry, 0, len(balances))
	for _, name := range slices.Sorted(maps.Keys(balances)) {
		if balances[name] != 0 {
			entries = append(entries, &exchangev1.LedgerEntry{Account: name, Amount: int64(balances[name])})
		}
	}
	return entries
}

func (e *Engine) emitAccount(userID string) {
	a := e.Accounts[userID]
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_AccountChanged{AccountChanged: &exchangev1.AccountChanged{
		UserId: userID, Available: int64(a.Available), InOrders: int64(a.InOrders),
	}}})
}

// Ledger accounts that belong to the exchange itself.
const (
	housePrefix     = "house:"
	ledgerFaucet    = housePrefix + "faucet"
	ledgerFees      = housePrefix + "fees"
	ledgerInsurance = housePrefix + "insurance"
	// ledgerClearing is the other side of every profit and loss. One trader can
	// realize a profit while the opposite position is still open.
	ledgerClearing = housePrefix + "pnl_clearing"
)

func ledgerWallet(userID string) string { return "user:" + userID + ":wallet" }

func ledgerMargin(userID, symbol string) string { return "user:" + userID + ":margin:" + symbol }

// posting collects the entries of one ledger transaction.
type posting struct{ entries []*exchangev1.LedgerEntry }

// add changes one ledger account. Several changes to the same account become
// one entry.
func (p *posting) add(account string, amount fixed.USDT) {
	for _, e := range p.entries {
		if e.GetAccount() == account {
			e.Amount += int64(amount)
			return
		}
	}
	p.entries = append(p.entries, &exchangev1.LedgerEntry{Account: account, Amount: int64(amount)})
}

// post emits the transaction. Entries that ended up as zero are left out.
func (e *Engine) post(reason string, p *posting) {
	p.entries = slices.DeleteFunc(p.entries, func(entry *exchangev1.LedgerEntry) bool { return entry.GetAmount() == 0 })
	if len(p.entries) == 0 {
		return
	}
	for _, entry := range p.entries {
		if strings.HasPrefix(entry.GetAccount(), housePrefix) {
			e.House[entry.GetAccount()] += fixed.USDT(entry.GetAmount())
		}
	}
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_MoneyMoved{MoneyMoved: &exchangev1.MoneyMoved{
		Reason: reason, Entries: p.entries,
	}}})
}

// moveMoney records that amount went from one ledger account to another.
func (e *Engine) moveMoney(reason, from, to string, amount fixed.USDT) {
	p := &posting{}
	p.add(from, -amount)
	p.add(to, amount)
	e.post(reason, p)
}

// recentIDs remembers ids for a limited time, to recognize repeated requests.
type recentIDs struct {
	until map[string]int64
	queue []string // the same ids, oldest first
}

func newRecentIDs() recentIDs { return recentIDs{until: map[string]int64{}} }

// add remembers id until the given time. It returns false when it already
// knows the id. Every call must use the same duration, so that the queue stays
// sorted by time.
func (r *recentIDs) add(id string, now, until int64) bool {
	for len(r.queue) > 0 && r.until[r.queue[0]] < now {
		delete(r.until, r.queue[0])
		r.queue = r.queue[1:]
	}
	if _, known := r.until[id]; known {
		return false
	}
	r.until[id] = until
	r.queue = append(r.queue, id)
	return true
}
