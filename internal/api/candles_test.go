package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"crypto-exchange/gen/db"
	"crypto-exchange/internal/candles"
)

var noon = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

// fakeCandles always has one candle and one trade.
type fakeCandles struct {
	err   error
	asked *string
	added *[]int64
	moved []candles.Candle
}

func (f fakeCandles) History(_ context.Context, symbol string, i candles.Interval, before time.Time, n int) ([]candles.Candle, error) {
	if f.asked != nil {
		*f.asked = strings.Join([]string{symbol, i.Name, before.Format(time.RFC3339), string(rune('0' + n%10))}, " ")
	}
	return []candles.Candle{{Symbol: symbol, Interval: i.Name, Start: noon, Open: 600_000, High: 600_005, Low: 599_990, Close: 600_001, Volume: 1500, Bought: 900}}, f.err
}

func (f fakeCandles) CustomHistory(ctx context.Context, symbol string, c candles.Custom, before time.Time, n int) ([]candles.Candle, error) {
	return f.History(ctx, symbol, candles.Interval{Name: "custom " + c.Name}, before, n)
}

func (f fakeCandles) Trades(context.Context, string) ([]db.Trade, error) {
	return []db.Trade{{Symbol: "BTC", TradeID: 3, Price: 600_005, Qty: 100, TakerSide: "sell", CreatedAt: noon}}, f.err
}

func (f fakeCandles) Start(context.Context, []string) (candles.Position, error) {
	return candles.Position{Record: 4, Command: 4}, f.err
}

func (f fakeCandles) Add(_ string, price, _ int64, bought bool, _ time.Time) []candles.Candle {
	if bought {
		price = -price // So that a test can tell the sides apart.
	}
	if f.added != nil {
		*f.added = append(*f.added, price)
	}
	return nil
}

func (f fakeCandles) Changed() []candles.Candle { return f.moved }

func TestCandles_Answer(t *testing.T) {
	t.Parallel()
	d := testDeps()
	asked := ""
	d.Candles = fakeCandles{asked: &asked}
	resp := sendTo(d, "GET", "/api/v1/markets/BTC/candles?interval=4h&before=2026-01-02T12:00:00Z&limit=7", "", func(*http.Request) {})
	want := `[{"time":"2026-01-02T12:00:00Z","open":"60000.0","high":"60000.5","low":"59999.0","close":"60000.1","volume":"1.500","buy_volume":"0.900"}]`
	if got := strings.TrimSpace(resp.Body.String()); resp.Code != 200 || got != want {
		t.Errorf("got %d %s\nwant %s", resp.Code, got, want)
	}
	if asked != "BTC 4h 2026-01-02T12:00:00Z 7" {
		t.Errorf("asked for %q", asked)
	}
	sendTo(d, "GET", "/api/v1/markets/BTC/candles?interval=7m&before=2026-01-02T12:00:00Z&limit=7", "", func(*http.Request) {})
	if asked != "BTC custom 7m 2026-01-02T12:00:00Z 7" {
		t.Errorf("asked for %q", asked)
	}
}

func TestCandles_BadRequests(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]int{
		"interval=1m":                  200,
		"interval=1m&limit=1000":       200,
		"":                             400,
		"interval=2m":                  200,
		"interval=12M":                 200,
		"interval=60m":                 400,
		"interval=2s":                  400,
		"interval=1m&limit=1001":       400,
		"interval=1m&limit=0":          400,
		"interval=1m&limit=ten":        400,
		"interval=1m&before=yesterday": 400,
		"interval=1m&before=0001-01-01T00:00:00Z": 400,
	} {
		if resp := sendTo(testDeps(), "GET", "/api/v1/markets/BTC/candles?"+query, "", func(*http.Request) {}); resp.Code != want {
			t.Errorf("%q: got %d, want %d", query, resp.Code, want)
		}
	}
	for _, path := range []string{"candles?interval=1m", "trades"} {
		if resp := sendTo(testDeps(), "GET", "/api/v1/markets/DOGE/"+path, "", func(*http.Request) {}); resp.Code != http.StatusNotFound {
			t.Errorf("%s of an unknown market: got %d, want 404", path, resp.Code)
		}
	}
}

func TestTrades_Answer(t *testing.T) {
	t.Parallel()
	resp := sendTo(testDeps(), "GET", "/api/v1/markets/BTC/trades", "", func(*http.Request) {})
	want := `[{"id":"3","price":"60000.5","quantity":"0.100","side":"sell","time":"2026-01-02T12:00:00Z"}]`
	if got := strings.TrimSpace(resp.Body.String()); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	d := testDeps()
	d.Candles = fakeCandles{err: errors.New("no database")}
	if resp := sendTo(d, "GET", "/api/v1/markets/BTC/trades", "", func(*http.Request) {}); resp.Code != 500 || strings.Contains(resp.Body.String(), "database") {
		t.Errorf("got %d %s, want a plain 500", resp.Code, resp.Body)
	}
}
