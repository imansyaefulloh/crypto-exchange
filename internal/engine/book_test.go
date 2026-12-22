package engine

import (
	"fmt"
	"slices"
	"testing"

	"crypto-exchange/internal/fixed"
)

func ids(b *bookSide) []string {
	var got []string
	for o := range b.all() {
		got = append(got, o.ID)
	}
	return got
}

func TestBookSide_BestPriceFirstThenOldest(t *testing.T) {
	t.Parallel()
	prices := []fixed.Price{100, 102, 101, 102, 100, 101}
	for _, tt := range []struct {
		side   Side
		want   []string
		best   fixed.Price
		remove []string
	}{
		{Buy, []string{"1", "3", "2", "5", "0", "4"}, 102, []string{"5", "0", "4"}},
		{Sell, []string{"0", "4", "2", "5", "1", "3"}, 100, []string{"5", "1", "3"}},
	} {
		b := &bookSide{side: tt.side}
		orders := map[string]*order{}
		for i, price := range prices {
			o := &order{ID: fmt.Sprint(i), Side: tt.side, Price: price, Remaining: 1}
			orders[o.ID] = o
			b.add(o)
		}
		if got := ids(b); !slices.Equal(got, tt.want) {
			t.Errorf("side %d: order = %v, want %v", tt.side, got, tt.want)
		}
		if got := b.best().Price; got != tt.best {
			t.Errorf("side %d: best price = %d, want %d", tt.side, got, tt.best)
		}

		// Remove the first of a level, the last of a level, and a whole level.
		for _, id := range tt.want[:3] {
			b.remove(orders[id])
		}
		if got := ids(b); !slices.Equal(got, tt.remove) {
			t.Errorf("side %d: after removing = %v, want %v", tt.side, got, tt.remove)
		}
		for _, id := range tt.want[3:] {
			b.remove(orders[id])
		}
		if b.best() != nil || len(b.levels) != 0 {
			t.Errorf("side %d: an empty book still has %d levels", tt.side, len(b.levels))
		}
	}
}

func TestBookSide_TopAddsUpEachPrice(t *testing.T) {
	t.Parallel()
	b := &bookSide{side: Sell}
	for _, o := range []*order{
		{ID: "a", Price: 10, Remaining: 1}, {ID: "b", Price: 10, Remaining: 2},
		{ID: "c", Price: 11, Remaining: 5}, {ID: "d", Price: 12, Remaining: 7},
	} {
		o.Side = Sell
		b.add(o)
	}
	b.reduce(b.best(), 1)
	if got, want := b.top(2), []Level{{10, 2}, {11, 5}}; !slices.Equal(got, want) {
		t.Errorf("top = %v, want %v", got, want)
	}
}

// The usual work of a market maker: it adds orders near the best price and
// removes them again. Run it with "make bench".
func BenchmarkBookSide_AddAndRemove(b *testing.B) {
	side := &bookSide{side: Buy}
	for i := range 1000 {
		side.add(&order{ID: fmt.Sprint(i), Side: Buy, Price: fixed.Price(1000 + i%100), Remaining: 1})
	}
	o := &order{ID: "x", Side: Buy, Remaining: 1}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		o.Price = fixed.Price(1050 + i%50)
		i++
		side.add(o)
		side.remove(o)
	}
}
