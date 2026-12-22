//go:build integration

package worker

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/candles"
)

const btc = "BTCUSDT-PERP"

// tradeAt saves the events of one trade between two users.
func (x *exchange) tradeAt(maker, taker string, tradeID, price, qty int64, at time.Time) {
	x.t.Helper()
	const order = "00000000-0000-4000-8000-000000000001"
	events := &exchangev1.Events{CommandOffset: x.offset, TimeMs: at.UnixMilli(), Events: []*exchangev1.Event{{Kind: &exchangev1.Event_Trade{Trade: &exchangev1.Trade{
		Symbol: btc, TradeId: tradeID, Price: price, Qty: qty, TakerSide: exchangev1.Side_SIDE_BUY,
		Maker: &exchangev1.Fill{OrderId: order, UserId: maker}, Taker: &exchangev1.Fill{OrderId: order, UserId: taker},
	}}}}}
	if err := x.saver.save(x.t.Context(), []*kgo.Record{eventRecord(x.t, x.offset, events)}); err != nil {
		x.t.Fatal(err)
	}
	x.offset++
}

// The same trades go through the database and through the live candles of the
// API. Both must come to the same result, whether or not the database has
// refreshed its candles.
func TestCandles_DatabaseAndLiveAgree(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	ana, ben := x.trader(1).String(), x.trader(1).String()
	random := rand.New(rand.NewPCG(1, 2))
	at := time.Now().UTC().Add(-40 * time.Hour).Truncate(time.Hour)

	first := candles.New(x.pool)
	if _, err := first.Start(t.Context(), []string{btc}); err != nil {
		t.Fatal(err)
	}
	closed := map[string][]candles.Candle{}
	add := func(s *candles.Service, id int64) {
		price, qty := 600_000+random.Int64N(1000), 1+random.Int64N(9)
		x.tradeAt(ana, ben, id, price, qty, at)
		for _, c := range s.Add(btc, price, qty, at) {
			closed[c.Interval] = append(closed[c.Interval], c)
		}
		// Often several trades in one minute, sometimes none for half an hour.
		at = at.Add([]time.Duration{0, 5 * time.Second, 20 * time.Second, 31 * time.Minute}[random.IntN(4)])
	}
	for id := range int64(150) {
		add(first, id+1)
	}

	// The API restarts in the middle of a candle.
	second := candles.New(x.pool)
	position, err := second.Start(t.Context(), []string{btc, "ETHUSDT-PERP"})
	if err != nil || position.Command != x.offset-1 {
		t.Fatalf("position = %+v, %v; want command %d", position, err, x.offset-1)
	}
	for id := range int64(100) {
		add(second, id+151)
	}

	compare := func(when string) {
		t.Helper()
		for _, interval := range candles.Intervals {
			// A service without live candles shows only what the database has.
			saved, err := candles.New(x.pool).History(t.Context(), btc, interval, at.Add(24*time.Hour), 5*24*60)
			if err != nil {
				t.Fatal(err)
			}
			if len(saved) == 0 {
				t.Fatalf("%s: no %s candles", when, interval.Name)
			}
			for _, c := range closed[interval.Name] {
				if !slices.Contains(saved, c) {
					t.Errorf("%s: the %s candle %+v isn't in the database", when, interval.Name, c)
				}
			}
			shown, err := second.History(t.Context(), btc, interval, time.Time{}, 1)
			if err != nil || len(shown) != 1 || shown[0] != saved[len(saved)-1] {
				t.Errorf("%s: the current %s candle is %+v, %v; want %+v", when, interval.Name, shown, err, saved[len(saved)-1])
			}
		}
	}
	compare("before a refresh")
	conn, err := x.pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(t.Context(), "SET ROLE NONE"); err != nil { // The app may not refresh candles.
		t.Fatal(err)
	}
	for _, interval := range candles.Intervals {
		if _, err := conn.Exec(t.Context(), "CALL refresh_continuous_aggregate('candles_"+interval.Name+"', NULL, now() - $1::interval)", interval.Length); err != nil {
			t.Fatal(err)
		}
	}
	compare("after a refresh")
}

func TestCandles_OpenAndCloseFollowTheTradeOrder(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	ana, ben := x.trader(1).String(), x.trader(1).String()
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	for i, price := range []int64{500, 900, 100, 700} { // All in the same millisecond.
		x.tradeAt(ana, ben, int64(i+1), price, 2, at)
	}
	got, err := candles.New(x.pool).History(t.Context(), btc, candles.Intervals[0], at.Add(time.Minute), 10)
	want := candles.Candle{Symbol: btc, Interval: "1m", Start: at, Open: 500, High: 900, Low: 100, Close: 700, Volume: 8}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	trades, err := candles.New(x.pool).Trades(t.Context(), btc)
	if err != nil || len(trades) != 4 || trades[0].Price != 700 || trades[3].Price != 500 {
		t.Errorf("trades = %+v, %v; want the newest first", trades, err)
	}
}

func TestCandles_OldDataIsDeleted(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	rows, err := x.pool.Query(t.Context(), `
		SELECT coalesce(ca.view_name, j.hypertable_name) || ' ' || (j.config ->> 'drop_after')
		FROM timescaledb_information.jobs j
		LEFT JOIN timescaledb_information.continuous_aggregates ca ON ca.materialization_hypertable_name = j.hypertable_name
		WHERE j.proc_name = 'policy_retention' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var rule string
		if err := rows.Scan(&rule); err != nil {
			t.Fatal(err)
		}
		got = append(got, rule)
	}
	want := []string{"candles_15m 1 year", "candles_1d 1 year", "candles_1h 1 year", "candles_1m 1 year", "candles_4h 1 year", "candles_5m 1 year", "trades 30 days"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
