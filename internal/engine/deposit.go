package engine

import (
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// The API stops repeating a deposit long before this time is over.
const depositMemoryMS = 24 * 60 * 60 * 1000

// maxBalance is a billion USDT. With this limit, no later calculation can
// become too large for 64 bits.
const maxBalance = 1_000_000_000 * fixed.USDTScale

func (e *Engine) deposit(userID string, d *exchangev1.Deposit) {
	id, amount := d.GetDepositId(), fixed.USDT(d.GetAmount())
	if userID == "" || id == "" {
		e.reject(userID, id, reasonInvalidCommand)
		return
	}
	a := e.Accounts[userID]
	if a == nil {
		a = &account{}
	}
	if amount <= 0 || amount > maxBalance || a.Available > maxBalance-amount {
		e.reject(userID, id, reasonInvalidAmount)
		return
	}
	if !e.DepositIDs.add(id, e.Now, e.Now+depositMemoryMS) {
		return
	}

	e.Accounts[userID] = a
	a.Available += amount
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_DepositCompleted{DepositCompleted: &exchangev1.DepositCompleted{
		DepositId: id, UserId: userID, Amount: int64(amount),
	}}})
	e.moveMoney("deposit", ledgerFaucet, ledgerWallet(userID), amount)
	e.touch(userID)
}
