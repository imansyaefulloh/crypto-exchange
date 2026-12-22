package trading

import exchangev1 "crypto-exchange/gen/exchange/v1"

// The API and the database use short words, which are easier to read than
// numbers.
var (
	sides    = map[string]exchangev1.Side{"buy": exchangev1.Side_SIDE_BUY, "sell": exchangev1.Side_SIDE_SELL}
	types    = map[string]exchangev1.OrderType{"limit": exchangev1.OrderType_ORDER_TYPE_LIMIT, "market": exchangev1.OrderType_ORDER_TYPE_MARKET}
	statuses = map[exchangev1.OrderStatus]string{
		exchangev1.OrderStatus_ORDER_STATUS_OPEN:             "open",
		exchangev1.OrderStatus_ORDER_STATUS_PARTIALLY_FILLED: "partially_filled",
		exchangev1.OrderStatus_ORDER_STATUS_FILLED:           "filled",
		exchangev1.OrderStatus_ORDER_STATUS_CANCELLED:        "cancelled",
		exchangev1.OrderStatus_ORDER_STATUS_REJECTED:         "rejected",
	}
)

// SideWord returns buy or sell.
func SideWord(s exchangev1.Side) string { return wordFor(sides, s) }

// OtherSideWord returns the side that trades with s.
func OtherSideWord(s exchangev1.Side) string {
	if s == exchangev1.Side_SIDE_BUY {
		return "sell"
	}
	return "buy"
}

// TypeWord returns limit or market.
func TypeWord(t exchangev1.OrderType) string { return wordFor(types, t) }

// StatusWord returns the state of an order, such as open.
func StatusWord(s exchangev1.OrderStatus) string { return statuses[s] }

func wordFor[T comparable](words map[string]T, value T) string {
	for word, v := range words {
		if v == value {
			return word
		}
	}
	return ""
}

var triggerKinds = map[exchangev1.TriggerKind]string{
	exchangev1.TriggerKind_TRIGGER_KIND_TAKE_PROFIT: "take_profit",
	exchangev1.TriggerKind_TRIGGER_KIND_STOP_LOSS:   "stop_loss",
}

// TriggerKindWord returns take_profit or stop_loss.
func TriggerKindWord(k exchangev1.TriggerKind) string { return triggerKinds[k] }

var triggerStatuses = map[exchangev1.TriggerStatus]string{
	exchangev1.TriggerStatus_TRIGGER_STATUS_ACTIVE:    "active",
	exchangev1.TriggerStatus_TRIGGER_STATUS_TRIGGERED: "triggered",
	exchangev1.TriggerStatus_TRIGGER_STATUS_CANCELLED: "cancelled",
}

// TriggerStatusWord returns the state of a trigger, such as active.
func TriggerStatusWord(s exchangev1.TriggerStatus) string { return triggerStatuses[s] }
