package engine

import (
	"iter"
	"slices"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// Side is the direction of an order.
type Side int8

// The two sides. Multiplying by a side gives profits the right sign.
const (
	Buy  Side = 1
	Sell Side = -1
)

// order is a request to trade that hasn't been completed yet.
type order struct {
	ID     string `json:"id"`
	UserID string `json:"user_id"`
	Symbol string `json:"symbol"`
	Side   Side   `json:"side"`
	// Type is a limit or market order.
	Type      exchangev1.OrderType `json:"type"`
	Price     fixed.Price          `json:"price"`
	Qty       fixed.Qty            `json:"qty"`
	Remaining fixed.Qty            `json:"remaining"`
	// ReduceOnly orders can only shrink a position, so they hold no money.
	ReduceOnly bool `json:"reduce_only"`
	// Reserved is the part of the user's money that this order holds.
	Reserved fixed.USDT `json:"reserved"`
	// ReservePrice is the price for which the money was reserved.
	ReservePrice fixed.Price `json:"reserve_price"`
	// TakeProfit and StopLoss are for the position that this order opens. Zero
	// means none.
	TakeProfit      fixed.Price `json:"take_profit,omitempty"`
	StopLoss        fixed.Price `json:"stop_loss,omitempty"`
	TriggersStarted bool        `json:"triggers_started,omitempty"`
	// Seq is higher for newer orders.
	Seq int64 `json:"seq"`

	// Where the order is in the book.
	level      *level
	prev, next *order
}

func (o *order) isMarket() bool { return o.Type == exchangev1.OrderType_ORDER_TYPE_MARKET }

// level holds all orders with one price, oldest first. The orders themselves
// form a linked list, so removing one from the middle is quick.
type level struct {
	price       fixed.Price
	total       fixed.Qty
	first, last *order
}

// bookSide holds the resting buy or sell orders of one market.
type bookSide struct {
	side Side
	// levels is sorted so that the best price is at the end. Most changes happen
	// near the best price, and changing the end of a slice moves little memory.
	levels []*level
}

// find returns the position of a price, or where to insert it.
func (b *bookSide) find(price fixed.Price) (int, bool) {
	return slices.BinarySearchFunc(b.levels, price, func(l *level, p fixed.Price) int {
		return int(l.price-p) * int(b.side)
	})
}

// add puts an order behind all others with the same price.
func (b *bookSide) add(o *order) {
	i, found := b.find(o.Price)
	if !found {
		b.levels = slices.Insert(b.levels, i, &level{price: o.Price})
	}
	l := b.levels[i]
	o.level, o.prev, o.next = l, l.last, nil
	if l.last == nil {
		l.first = o
	} else {
		l.last.next = o
	}
	l.last = o
	l.total += o.Remaining
}

// remove takes an order out of the book.
func (b *bookSide) remove(o *order) {
	l := o.level
	if o.prev == nil {
		l.first = o.next
	} else {
		o.prev.next = o.next
	}
	if o.next == nil {
		l.last = o.prev
	} else {
		o.next.prev = o.prev
	}
	l.total -= o.Remaining
	o.level, o.prev, o.next = nil, nil, nil
	if l.first == nil {
		i, _ := b.find(l.price)
		b.levels = slices.Delete(b.levels, i, i+1)
	}
}

// reduce makes a resting order smaller. It keeps its place in the queue.
func (b *bookSide) reduce(o *order, by fixed.Qty) {
	o.Remaining -= by
	o.level.total -= by
}

// best returns the order that trades next, or nil.
func (b *bookSide) best() *order {
	if len(b.levels) == 0 {
		return nil
	}
	return b.levels[len(b.levels)-1].first
}

// bestPrice returns the best price, or 0 when there are no orders.
func (b *bookSide) bestPrice() fixed.Price {
	if len(b.levels) == 0 {
		return 0
	}
	return b.levels[len(b.levels)-1].price
}

// all lists the orders in the order in which they would trade.
func (b *bookSide) all() iter.Seq[*order] {
	return func(yield func(*order) bool) {
		for _, l := range slices.Backward(b.levels) {
			for o := l.first; o != nil; o = o.next {
				if !yield(o) {
					return
				}
			}
		}
	}
}

// Level is the total quantity waiting at one price.
type Level struct {
	Price fixed.Price
	Qty   fixed.Qty
}

// top returns the best n prices.
func (b *bookSide) top(n int) []Level {
	levels := make([]Level, 0, min(n, len(b.levels)))
	for _, l := range slices.Backward(b.levels) {
		if len(levels) == n {
			break
		}
		levels = append(levels, Level{l.price, l.total})
	}
	return levels
}
