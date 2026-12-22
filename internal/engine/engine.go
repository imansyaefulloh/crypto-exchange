// Package engine decides everything that happens to money and orders.
//
// It is a plain calculation: the same commands in the same order always give
// the same events. It therefore uses no clock, network, files, or randomness,
// and the linter checks its imports. After a crash, running the old commands
// again rebuilds exactly the same state.
package engine

import (
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// Engine holds the state of the exchange. It is not safe for use by several
// goroutines; the runner package makes sure that only one uses it.
type Engine struct {
	// state is everything that a snapshot must contain.
	state
	// events collects what the current command causes.
	events []*exchangev1.Event
	// touched lists the users whose money the current command has changed.
	touched []string
	// moved lists the positions that it has changed.
	moved []positionKey
	// unchecked lists the positions that may have become unsafe.
	unchecked []positionKey
}

// New returns an exchange without any users.
func New(markets []Market) *Engine {
	e := &Engine{state: newState()}
	e.connect(markets)
	return e
}

// Offset returns the position of the last applied command, or -1.
func (e *Engine) Offset() int64 { return e.LastCommand }

// Apply carries out one command and returns what happened. The offset and time
// come from Kafka. It returns nil for a command that it has already applied.
func (e *Engine) Apply(cmd *exchangev1.Command, offset, timeMS int64) *exchangev1.Events {
	if offset <= e.LastCommand {
		return nil
	}
	first := e.LastCommand < 0
	e.LastCommand = offset
	e.Now = max(e.Now, timeMS) // Clocks can be set back, but our time can't.
	e.events, e.touched, e.moved, e.unchecked = nil, nil, nil, nil
	if first {
		e.moveMoney("insurance_seed", ledgerFaucet, ledgerInsurance, insuranceSeed)
	}

	switch action := cmd.GetAction().(type) {
	case *exchangev1.Command_Deposit:
		e.deposit(cmd.GetUserId(), action.Deposit)
	case *exchangev1.Command_PlaceOrder:
		e.place(cmd.GetUserId(), action.PlaceOrder)
	case *exchangev1.Command_CancelOrder:
		e.cancelOne(cmd.GetUserId(), action.CancelOrder.GetOrderId())
	case *exchangev1.Command_CancelAllOrders:
		e.cancelAll(cmd.GetUserId(), action.CancelAllOrders.GetSymbol(), reasonUser)
	case *exchangev1.Command_SetLeverage:
		e.setLeverage(cmd.GetUserId(), action.SetLeverage)
	case *exchangev1.Command_ReplaceQuotes:
		e.replaceQuotes(cmd.GetUserId(), action.ReplaceQuotes)
	case *exchangev1.Command_SetTriggers:
		e.setTriggers(cmd.GetUserId(), action.SetTriggers)
	case *exchangev1.Command_IndexTick:
		e.tick(cmd.GetUserId(), action.IndexTick)
	default:
		e.reject(cmd.GetUserId(), "", reasonInvalidCommand)
	}
	e.liquidateUnsafe()
	for _, key := range e.moved {
		e.emitPosition(key)
	}
	for _, userID := range e.touched {
		e.emitAccount(userID)
	}
	return &exchangev1.Events{CommandOffset: e.LastCommand, TimeMs: e.Now, Events: e.events}
}

// Reasons for refusing a command. Clients see them, so don't change them.
const (
	reasonInvalidCommand     = "invalid_command"
	reasonInvalidAmount      = "invalid_amount"
	reasonInsufficientMargin = "insufficient_margin"
)

// touch makes sure that the current command ends with the user's new balance.
// Sending it once, at the end, is enough.
func (e *Engine) touch(userID string) {
	if !slices.Contains(e.touched, userID) {
		e.touched = append(e.touched, userID)
	}
}

func (e *Engine) emit(events ...*exchangev1.Event) { e.events = append(e.events, events...) }

func (e *Engine) reject(userID, requestID, reason string) {
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_CommandRejected{CommandRejected: &exchangev1.CommandRejected{
		UserId: userID, RequestId: requestID, Reason: reason,
	}}})
}
