// Package candles knows the recent and past prices of every market.
package candles

import (
	"slices"
	"sync"
	"time"
)

// Interval is the length of a candle.
type Interval struct {
	Name   string
	Length time.Duration
}

// Intervals are all lengths that a chart can show. The migrations that create
// the candles must have the same ones. A month is missing, because its length
// changes, and because we delete trades before the longest one is complete.
var Intervals = []Interval{
	{"1m", time.Minute}, {"3m", 3 * time.Minute}, {"5m", 5 * time.Minute}, {"15m", 15 * time.Minute}, {"30m", 30 * time.Minute},
	{"1h", time.Hour}, {"2h", 2 * time.Hour}, {"4h", 4 * time.Hour}, {"6h", 6 * time.Hour}, {"8h", 8 * time.Hour}, {"12h", 12 * time.Hour},
	{"1d", 24 * time.Hour}, {"1w", 7 * 24 * time.Hour},
}

// ParseInterval finds an interval by its name.
func ParseInterval(name string) (Interval, bool) {
	i := slices.IndexFunc(Intervals, func(i Interval) bool { return i.Name == name })
	if i < 0 {
		return Interval{}, false
	}
	return Intervals[i], true
}

// part is the length of the counted buys that make up this interval. The
// migration that creates them has the same ones.
func (i Interval) part() string {
	part := "1m"
	for _, name := range []string{"15m", "1h", "1d"} {
		if longer, _ := ParseInterval(name); i.Length%longer.Length == 0 {
			part = name // The longest one needs the fewest rows.
		}
	}
	return part
}

// Candle sums up the trades of one interval. Prices are in ticks and the volume
// is in lots. Bought is the part of the volume where the taker was the buyer.
type Candle struct {
	Symbol, Interval               string
	Start                          time.Time
	Open, High, Low, Close, Volume int64
	Bought                         int64
}

type series struct{ symbol, interval string }

// live builds the newest candles from trades. It is always a moment ahead of
// the database. For each series it keeps the current candle and the one before,
// which the database may not have completely.
type live struct {
	mu      sync.Mutex
	candles map[series][]Candle
	dirty   map[series]bool
}

func newLive() *live {
	return &live{candles: map[series][]Candle{}, dirty: map[series]bool{}}
}

// seed sets the candles to continue from. They must be sorted by time.
func (l *live) seed(saved []Candle) {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.candles)
	for _, c := range saved {
		key := series{c.Symbol, c.Interval}
		l.candles[key] = append(l.candles[key], c)
		l.dirty[key] = true
	}
}

// add adds a trade to its candle in every interval. It returns candles that
// ended with a change that nobody has heard about. Without them, a client would
// never see the end of these candles.
func (l *live) add(symbol string, price, qty int64, bought bool, at time.Time) (closed []Candle) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var buys int64
	if bought {
		buys = qty
	}
	for _, interval := range Intervals {
		key := series{symbol, interval.Name}
		start := at.UTC().Truncate(interval.Length)
		all := l.candles[key]
		// The engine's time never goes back, so only the last one can match.
		if n := len(all); n > 0 && all[n-1].Start.Equal(start) {
			c := &all[n-1]
			c.High, c.Low, c.Close, c.Volume = max(c.High, price), min(c.Low, price), price, c.Volume+qty
			c.Bought += buys
		} else {
			if n > 0 && l.dirty[key] {
				closed = append(closed, all[n-1])
			}
			l.candles[key] = append(all[max(0, n-1):n:n], Candle{
				Symbol: symbol, Interval: interval.Name, Start: start, Open: price, High: price, Low: price, Close: price, Volume: qty, Bought: buys,
			})
		}
		l.dirty[key] = true
	}
	return closed
}

// changed returns the current candles that changed since the last call.
func (l *live) changed() []Candle {
	l.mu.Lock()
	defer l.mu.Unlock()
	var changed []Candle
	for key := range l.dirty {
		all := l.candles[key]
		changed = append(changed, all[len(all)-1])
	}
	clear(l.dirty)
	return changed
}

// recent returns the last two candles, or fewer if there aren't as many.
func (l *live) recent(symbol, interval string) []Candle {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.candles[series{symbol, interval}])
}

// merge adds live candles to saved ones. Both are sorted by time. A candle's
// volume only grows, so of two versions, the one with more volume is newer.
func merge(saved, live []Candle) []Candle {
	merged := slices.Clone(saved)
	for _, c := range live {
		i, found := slices.BinarySearchFunc(merged, c, func(a, b Candle) int { return a.Start.Compare(b.Start) })
		if !found {
			merged = slices.Insert(merged, i, c)
		} else if c.Volume > merged[i].Volume {
			merged[i] = c
		}
	}
	return merged
}
