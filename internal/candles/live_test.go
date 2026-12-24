package candles

import (
	"reflect"
	"testing"
	"time"
)

var noon = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

const btc = "BTCUSDT-PERP"

// only returns the candles of one interval.
func only(all []Candle, interval string) []Candle {
	var found []Candle
	for _, c := range all {
		if c.Interval == interval {
			found = append(found, c)
		}
	}
	return found
}

func TestLive_BuildsACandleFromTrades(t *testing.T) {
	t.Parallel()
	l := newLive()
	for i, price := range []int64{100, 130, 90, 110} {
		if closed := l.add(btc, price, 5, price < 100, noon.Add(time.Duration(i)*10*time.Second)); len(closed) != 0 {
			t.Errorf("trade %d closed %v", i, closed)
		}
	}
	want := []Candle{{Symbol: btc, Interval: "1m", Start: noon, Open: 100, High: 130, Low: 90, Close: 110, Volume: 20, Bought: 5}}
	if got := l.recent(btc, "1m"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLive_StartsEveryIntervalAtTheRightTime(t *testing.T) {
	t.Parallel()
	l := newLive()
	l.add(btc, 1, 1, true, time.Date(2026, 1, 2, 15, 59, 59, 999e6, time.UTC))
	starts := map[string]string{
		"1m": "2026-01-02T15:59:00Z", "3m": "2026-01-02T15:57:00Z", "5m": "2026-01-02T15:55:00Z", "15m": "2026-01-02T15:45:00Z", "30m": "2026-01-02T15:30:00Z",
		"1h": "2026-01-02T15:00:00Z", "2h": "2026-01-02T14:00:00Z", "4h": "2026-01-02T12:00:00Z", "6h": "2026-01-02T12:00:00Z", "8h": "2026-01-02T08:00:00Z", "12h": "2026-01-02T12:00:00Z",
		"1d": "2026-01-02T00:00:00Z", "1w": "2025-12-29T00:00:00Z", // A week begins on Monday.
	}
	if len(starts) != len(Intervals) {
		t.Errorf("%d intervals, but this test knows %d", len(Intervals), len(starts))
	}
	for interval, want := range starts {
		got := l.recent(btc, interval)
		if len(got) != 1 || got[0].Start.Format(time.RFC3339) != want {
			t.Errorf("%s: got %+v, want a start at %s", interval, got, want)
		}
	}
}

func TestLive_ReportsTheLastStateOfAClosedCandle(t *testing.T) {
	t.Parallel()
	l := newLive()
	l.add(btc, 100, 1, true, noon)
	l.changed()
	l.add(btc, 105, 1, false, noon.Add(59*time.Second)) // Nobody has asked for this change yet.
	closed := l.add(btc, 200, 1, true, noon.Add(time.Minute))
	want := []Candle{{Symbol: btc, Interval: "1m", Start: noon, Open: 100, High: 105, Low: 100, Close: 105, Volume: 2, Bought: 1}}
	if !reflect.DeepEqual(closed, want) {
		t.Errorf("closed %+v, want %+v", closed, want)
	}
	if got := l.recent(btc, "1m"); len(got) != 2 || got[0] != want[0] || got[1].Open != 200 || got[1].Volume != 1 {
		t.Errorf("recent = %+v", got)
	}
}

func TestLive_ChangedReportsEveryChangeOnce(t *testing.T) {
	t.Parallel()
	l := newLive()
	l.add(btc, 100, 1, true, noon)
	if got := l.changed(); len(got) != len(Intervals) {
		t.Errorf("%d candles changed, want %d", len(got), len(Intervals))
	}
	if got := l.changed(); len(got) != 0 {
		t.Errorf("reported again: %v", got)
	}
}

func TestLive_ContinuesFromSavedCandles(t *testing.T) {
	t.Parallel()
	l := newLive()
	l.seed([]Candle{{Symbol: btc, Interval: "1m", Start: noon, Open: 100, High: 130, Low: 90, Close: 110, Volume: 20, Bought: 8}})
	if got := only(l.changed(), "1m"); len(got) != 1 {
		t.Errorf("clients weren't told about the saved candle: %v", got)
	}
	l.add(btc, 140, 1, true, noon.Add(30*time.Second))
	want := Candle{Symbol: btc, Interval: "1m", Start: noon, Open: 100, High: 140, Low: 90, Close: 140, Volume: 21, Bought: 9}
	if got := l.recent(btc, "1m"); len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	at := func(minute int, volume int64) Candle {
		return Candle{Start: noon.Add(time.Duration(minute) * time.Minute), Volume: volume}
	}
	tests := map[string]struct{ saved, live, want []Candle }{
		"nothing saved yet":         {nil, []Candle{at(0, 1)}, []Candle{at(0, 1)}},
		"nothing live":              {[]Candle{at(0, 1)}, nil, []Candle{at(0, 1)}},
		"the database is behind":    {[]Candle{at(0, 1), at(1, 2)}, []Candle{at(1, 5), at(2, 1)}, []Candle{at(0, 1), at(1, 5), at(2, 1)}},
		"the database is ahead":     {[]Candle{at(0, 1), at(1, 7), at(2, 1)}, []Candle{at(0, 1), at(1, 5)}, []Candle{at(0, 1), at(1, 7), at(2, 1)}},
		"a candle is still missing": {[]Candle{at(0, 1)}, []Candle{at(3, 1)}, []Candle{at(0, 1), at(3, 1)}},
	}
	for name, tt := range tests {
		if got := merge(tt.saved, tt.live); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}
