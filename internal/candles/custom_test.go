package candles

import (
	"reflect"
	"testing"
	"time"
)

func TestParseCustom(t *testing.T) {
	t.Parallel()
	bases := map[string]string{
		"2m": "1m", "7m": "1m", "9m": "3m", "10m": "5m", "45m": "15m", "59m": "1m",
		"5h": "1h", "10h": "2h", "18h": "6h", "23h": "1h", "3d": "1d", "365d": "1d", "2w": "1w", "52w": "1w", "1M": "1d", "12M": "1d",
	}
	for name, want := range bases {
		if c, ok := ParseCustom(name); !ok || c.Name != name || c.base.Name != want {
			t.Errorf("%s: got %+v, %v; want it made of %s", name, c, ok, want)
		}
	}
	for _, name := range []string{"", "m", "7", "0m", "-7m", "+7m", "07m", "7.5m", " 7m", "7m ", "1m", "60m", "24h", "366d", "53w", "13M", "7s", "7y", "99999999999999999999m"} {
		if c, ok := ParseCustom(name); ok {
			t.Errorf("%q was accepted as %+v", name, c)
		}
	}
}

func TestCustom_StartsAtTheRightTime(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 23, 39, 59, 999e6, time.UTC) // a Wednesday
	for name, want := range map[string]string{
		// Below a day, the candles begin again at midnight.
		"7m": "2026-12-23T23:34:00Z", "59m": "2026-12-23T23:36:00Z", "45m": "2026-12-23T23:15:00Z", "5h": "2026-12-23T20:00:00Z", "23h": "2026-12-23T23:00:00Z",
		"1w": "2026-12-21T00:00:00Z", "7d": "2026-12-21T00:00:00Z",
		"1M": "2026-12-01T00:00:00Z", "3M": "2026-10-01T00:00:00Z", "5M": "2026-09-01T00:00:00Z", "12M": "2026-01-01T00:00:00Z",
	} {
		c, _ := ParseCustom(name)
		if got := c.start(at).Format(time.RFC3339); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
	// Longer ones follow each other without a gap.
	for _, name := range []string{"3d", "2w"} {
		c, _ := ParseCustom(name)
		length := time.Duration(c.size) * c.base.Length
		first := c.start(at)
		if got := c.start(first.Add(length)); !got.Equal(first.Add(length)) || !c.start(first.Add(length-1)).Equal(first) {
			t.Errorf("%s: after %s comes %s", name, first, got)
		}
	}
}

func TestCustom_Join(t *testing.T) {
	t.Parallel()
	c, _ := ParseCustom("7m")
	midnight := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	at := func(minute int, open, high, low, last, volume int64) Candle {
		return Candle{Symbol: btc, Interval: "1m", Start: midnight.Add(time.Duration(minute) * time.Minute), Open: open, High: high, Low: low, Close: last, Volume: volume, Bought: volume / 10}
	}
	want := func(minute int, open, high, low, last, volume int64) Candle {
		joined := at(minute, open, high, low, last, volume)
		joined.Interval = "7m"
		return joined
	}
	got := c.join([]Candle{at(-2, 9, 9, 9, 9, 1), at(-1, 8, 8, 8, 8, 1), at(0, 5, 8, 4, 6, 10), at(3, 6, 7, 2, 3, 20), at(21, 3, 3, 3, 3, 1)})
	if wants := []Candle{want(-5, 9, 9, 8, 8, 2), want(0, 5, 8, 2, 3, 30), want(21, 3, 3, 3, 3, 1)}; !reflect.DeepEqual(got, wants) {
		t.Errorf("got  %+v\nwant %+v", got, wants)
	}
	if got := c.join(nil); len(got) != 0 {
		t.Errorf("made %+v from nothing", got)
	}
}
