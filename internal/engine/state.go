package engine

import (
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
}

func newState() state {
	return state{
		LastCommand: -1, Accounts: map[string]*account{}, DepositIDs: newRecentIDs(), House: map[string]fixed.USDT{},
	}
}

// account is the money of one user that isn't part of a position.
type account struct {
	Available fixed.USDT `json:"available"` // can be used now
	InOrders  fixed.USDT `json:"in_orders"` // reserved for open orders
}

// AccountView is a copy of an account, safe to keep.
type AccountView struct {
	Available fixed.USDT
	InOrders  fixed.USDT
}

// Account returns the money of a user. Unknown users have none.
func (e *Engine) Account(userID string) AccountView {
	a, ok := e.Accounts[userID]
	if !ok {
		return AccountView{}
	}
	return AccountView(*a)
}

func (e *Engine) emitAccount(userID string, a *account) {
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_AccountChanged{AccountChanged: &exchangev1.AccountChanged{
		UserId: userID, Available: int64(a.Available), InOrders: int64(a.InOrders),
	}}})
}

// Ledger accounts that belong to the exchange itself.
const (
	housePrefix  = "house:"
	ledgerFaucet = housePrefix + "faucet"
)

func ledgerWallet(userID string) string { return "user:" + userID + ":wallet" }

// moveMoney records that amount went from one ledger account to another.
func (e *Engine) moveMoney(reason, from, to string, amount fixed.USDT) {
	for _, entry := range []struct {
		account string
		amount  fixed.USDT
	}{{from, -amount}, {to, amount}} {
		if strings.HasPrefix(entry.account, housePrefix) {
			e.House[entry.account] += entry.amount
		}
	}
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_MoneyMoved{MoneyMoved: &exchangev1.MoneyMoved{
		Reason: reason,
		Entries: []*exchangev1.LedgerEntry{
			{Account: from, Amount: -int64(amount)},
			{Account: to, Amount: int64(amount)},
		},
	}}})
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
