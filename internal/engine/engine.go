// Package engine decides everything that happens to money and orders.
//
// It is a plain calculation: the same commands in the same order always give
// the same events. It therefore uses no clock, network, files, or randomness,
// and the linter checks its imports. After a crash, running the old commands
// again rebuilds exactly the same state.
package engine

import exchangev1 "crypto-exchange/gen/exchange/v1"

// Engine holds the state of the exchange. It is not safe for use by several
// goroutines; the runner package makes sure that only one uses it.
type Engine struct {
	offset int64 // the last applied command
	now    int64 // its time, in milliseconds since 1970

	accounts map[string]*account
	deposits recentIDs

	// events collects what the current command causes.
	events []*exchangev1.Event
}

// New returns an exchange without any users.
func New() *Engine {
	return &Engine{offset: -1, accounts: map[string]*account{}, deposits: newRecentIDs()}
}

// Offset returns the position of the last applied command, or -1.
func (e *Engine) Offset() int64 { return e.offset }

// Apply carries out one command and returns what happened. The offset and time
// come from Kafka. It returns nil for a command that it has already applied.
func (e *Engine) Apply(cmd *exchangev1.Command, offset, timeMS int64) *exchangev1.Events {
	if offset <= e.offset {
		return nil
	}
	e.offset = offset
	e.now = max(e.now, timeMS) // Clocks can be set back, but our time can't.
	e.events = nil

	switch action := cmd.GetAction().(type) {
	case *exchangev1.Command_Deposit:
		e.deposit(cmd.GetUserId(), action.Deposit)
	default:
		e.reject(cmd.GetUserId(), "", reasonInvalidCommand)
	}
	return &exchangev1.Events{CommandOffset: e.offset, TimeMs: e.now, Events: e.events}
}

// Reasons for refusing a command. Clients see them, so don't change them.
const (
	reasonInvalidCommand = "invalid_command"
	reasonInvalidAmount  = "invalid_amount"
)

func (e *Engine) emit(events ...*exchangev1.Event) { e.events = append(e.events, events...) }

func (e *Engine) reject(userID, requestID, reason string) {
	e.emit(&exchangev1.Event{Kind: &exchangev1.Event_CommandRejected{CommandRejected: &exchangev1.CommandRejected{
		UserId: userID, RequestId: requestID, Reason: reason,
	}}})
}
