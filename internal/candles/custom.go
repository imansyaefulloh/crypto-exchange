package candles

import (
	"context"
	"slices"
	"strconv"
	"time"
)

const (
	day = 24 * time.Hour
	// maxJoined limits how many saved candles one request joins. It's enough for
	// 500 candles of 59 minutes, which consist of single minutes.
	maxJoined = 30_000
	// Saved candles are deleted after a year, so looking further back is useless.
	maxAge = 2 * 365 * day
)

// Custom is an interval that somebody has made up, such as 7m. The database
// doesn't have its candles. We join them from shorter ones when they are needed.
type Custom struct {
	Name  string
	count int  // the 7 in 7m
	unit  byte // m, h, d, w, or M for months
	base  Interval
	size  int // At most this many base candles make one of these.
}

// ParseCustom reads a name such as 7m, 5h, 3d, 2w, or 1M. The largest numbers
// are 59 minutes, 23 hours, 365 days, 52 weeks, and 12 months.
func ParseCustom(name string) (Custom, bool) {
	if len(name) < 2 {
		return Custom{}, false
	}
	digits, unit := name[:len(name)-1], name[len(name)-1]
	count, err := strconv.Atoi(digits)
	limit := map[byte]int{'m': 59, 'h': 23, 'd': 365, 'w': 52, 'M': 12}[unit]
	// Every interval has just one name, so 07m and +7m are wrong.
	if err != nil || strconv.Itoa(count) != digits || count < 1 || count > limit {
		return Custom{}, false
	}
	c := Custom{Name: name, count: count, unit: unit}
	switch unit {
	case 'M':
		c.base, _ = ParseInterval("1d")
		c.size = 31 * count
		return c, true
	case 'd', 'w':
		c.base, _ = ParseInterval("1" + string(unit))
		c.size = count
		return c, true
	}
	length := c.length()
	for _, i := range slices.Backward(Intervals) {
		if i.Length < length && length%i.Length == 0 { // The longest one needs the fewest candles.
			c.base, c.size = i, int(length/i.Length)
			return c, true
		}
	}
	return Custom{}, false
}

// length is how long a candle is, unless the unit is months.
func (c Custom) length() time.Duration {
	return time.Duration(c.count) * map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': day, 'w': 7 * day}[c.unit]
}

// start returns when the candle with this moment begins. Candles of minutes and
// hours begin again at midnight UTC, so the last one of a day can be shorter.
// The website does the same in candles.ts.
func (c Custom) start(at time.Time) time.Time {
	at = at.UTC()
	switch c.unit {
	case 'M':
		months := at.Year()*12 + int(at.Month()) - 1
		months -= months % c.count
		return time.Date(months/12, time.Month(months%12+1), 1, 0, 0, 0, 0, time.UTC)
	case 'd', 'w':
		return at.Truncate(c.length())
	}
	midnight := at.Truncate(day)
	return midnight.Add(at.Sub(midnight).Truncate(c.length()))
}

// join makes candles from the shorter ones, which must be sorted by time.
func (c Custom) join(shorter []Candle) []Candle {
	var joined []Candle
	for _, s := range shorter {
		start := c.start(s.Start)
		if n := len(joined); n > 0 && joined[n-1].Start.Equal(start) {
			last := &joined[n-1]
			last.High, last.Low, last.Close, last.Volume = max(last.High, s.High), min(last.Low, s.Low), s.Close, last.Volume+s.Volume
			last.Bought += s.Bought
			continue
		}
		s.Interval, s.Start = c.Name, start
		joined = append(joined, s)
	}
	return joined
}

// CustomHistory is like History for a custom interval. There can be fewer than
// n candles, because it joins only a limited number of shorter ones.
func (s *Service) CustomHistory(ctx context.Context, symbol string, c Custom, before time.Time, n int) ([]Candle, error) {
	end := before
	if before.IsZero() {
		recent := s.live.recent(symbol, c.base.Name)
		if len(recent) == 0 {
			return nil, nil // There has never been a trade.
		}
		end = recent[len(recent)-1].Start.Add(c.base.Length)
		before = end
	} else {
		// The last candle may begin before this time and end after it.
		end = c.start(before).Add(time.Duration(c.size) * c.base.Length)
	}
	count := min(n*c.size, maxJoined, int(maxAge/c.base.Length))
	// The first candle must be complete too.
	from := c.start(end.Add(-time.Duration(count) * c.base.Length))
	shorter, err := s.History(ctx, symbol, c.base, end, int(end.Sub(from)/c.base.Length))
	if err != nil {
		return nil, err
	}
	joined := slices.DeleteFunc(c.join(shorter), func(c Candle) bool { return !c.Start.Before(before) })
	return joined[max(0, len(joined)-n):], nil
}
