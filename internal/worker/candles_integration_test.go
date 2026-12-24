//go:build integration

package worker

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/candles"
	"crypto-exchange/internal/testkit"
)

const btc = "BTCUSDT-PERP"

// tradeAt saves the events of one trade between two users.
func (x *exchange) tradeAt(maker, taker string, tradeID, price, qty int64, side exchangev1.Side, at time.Time) {
	x.t.Helper()
	const order = "00000000-0000-4000-8000-000000000001"
	events := &exchangev1.Events{CommandOffset: x.offset, TimeMs: at.UnixMilli(), Events: []*exchangev1.Event{{Kind: &exchangev1.Event_Trade{Trade: &exchangev1.Trade{
		Symbol: btc, TradeId: tradeID, Price: price, Qty: qty, TakerSide: side,
		Maker: &exchangev1.Fill{OrderId: order, UserId: maker}, Taker: &exchangev1.Fill{OrderId: order, UserId: taker},
	}}}}}
	if err := x.saver.save(x.t.Context(), []*kgo.Record{eventRecord(x.t, x.offset, events)}); err != nil {
		x.t.Fatal(err)
	}
	x.offset++
}

// pauseJobs stops the refreshes in the background. This test saves old trades,
// and a refresh between two of them would keep half of a candle. Real trades are
// new, and a refresh never touches the newest candle.
func pauseJobs(t *testing.T, owner *pgxpool.Pool) {
	t.Helper()
	if _, err := owner.Exec(t.Context(), `
		SELECT alter_job(job_id, scheduled => false) FROM timescaledb_information.jobs
		WHERE proc_name = 'policy_refresh_continuous_aggregate'`); err != nil {
		t.Fatal(err)
	}
	for running := 1; running > 0; time.Sleep(50 * time.Millisecond) {
		if err := owner.QueryRow(t.Context(), `
			SELECT count(*) FROM timescaledb_information.job_stats s JOIN timescaledb_information.jobs j USING (job_id)
			WHERE s.job_status = 'Running' AND j.proc_name = 'policy_refresh_continuous_aggregate'`).Scan(&running); err != nil {
			t.Fatal(err)
		}
	}
}

// The same trades go through the database and through the live candles of the
// API. Both must come to the same result, whether or not the database has
// refreshed its candles.
func TestCandles_DatabaseAndLiveAgree(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	owner := testkit.Owner(t, x.pool) // The app may not change or refresh candles.
	pauseJobs(t, owner)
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
		side := []exchangev1.Side{exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL}[random.IntN(2)]
		x.tradeAt(ana, ben, id, price, qty, side, at)
		for _, c := range s.Add(btc, price, qty, side == exchangev1.Side_SIDE_BUY, at) {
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
		// Joined candles must be the same as the ones that the database makes.
		for _, name := range []string{"3m", "30m", "2h", "8h", "1w"} {
			interval, _ := candles.ParseInterval(name)
			custom, _ := candles.ParseCustom(name)
			for _, before := range []time.Time{{}, at.Add(-20*time.Hour - 17*time.Second)} {
				want, err := second.History(t.Context(), btc, interval, before, 20)
				if err != nil {
					t.Fatal(err)
				}
				got, err := second.CustomHistory(t.Context(), btc, custom, before, 20)
				// Without trades, there is no candle. So joined ones can go back further.
				if err != nil || len(want) == 0 || len(got) < len(want) || !slices.Equal(got[len(got)-len(want):], want) {
					t.Errorf("%s: joined %s candles before %s are\n%+v, %v; want\n%+v", when, name, before, got, err, want)
				}
			}
		}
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
	for _, interval := range candles.Intervals {
		if _, err := owner.Exec(t.Context(), "CALL refresh_continuous_aggregate('candles_"+interval.Name+"', NULL, now() - $1::interval)", interval.Length); err != nil {
			t.Fatal(err)
		}
	}
	for _, part := range []string{"1m", "15m", "1h", "1d"} {
		if _, err := owner.Exec(t.Context(), "CALL refresh_continuous_aggregate('buys_"+part+"', NULL, now() - INTERVAL '1 day')"); err != nil {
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
		side := exchangev1.Side_SIDE_SELL
		if price == 900 {
			side = exchangev1.Side_SIDE_BUY
		}
		x.tradeAt(ana, ben, int64(i+1), price, 2, side, at)
	}
	got, err := candles.New(x.pool).History(t.Context(), btc, candles.Intervals[0], at.Add(time.Minute), 10)
	want := candles.Candle{Symbol: btc, Interval: "1m", Start: at, Open: 500, High: 900, Low: 100, Close: 700, Volume: 8, Bought: 2}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	trades, err := candles.New(x.pool).Trades(t.Context(), btc)
	if err != nil || len(trades) != 4 || trades[0].Price != 700 || trades[3].Price != 500 {
		t.Errorf("trades = %+v, %v; want the newest first", trades, err)
	}
}

// Candles live longer than trades. If the buys were first counted after the
// trades were gone, we don't know them. Half of the volume is neutral.
func TestCandles_UnknownBuysAreNeutral(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	owner := testkit.Owner(t, x.pool)
	pauseJobs(t, owner)
	at := time.Now().UTC().Add(-48 * time.Hour).Truncate(24 * time.Hour)
	x.tradeAt(x.trader(1).String(), x.trader(1).String(), 1, 500, 9, exchangev1.Side_SIDE_SELL, at)
	for _, sql := range []string{
		"CALL refresh_continuous_aggregate('candles_1h', NULL, now() - INTERVAL '1 day')",
		"DELETE FROM trades",
		"CALL refresh_continuous_aggregate('buys_1h', NULL, now() - INTERVAL '1 day')",
	} {
		if _, err := owner.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	hour, _ := candles.ParseInterval("1h")
	got, err := candles.New(x.pool).History(t.Context(), btc, hour, at.Add(time.Hour), 1)
	if err != nil || len(got) != 1 || got[0].Volume != 9 || got[0].Bought != 4 {
		t.Errorf("got %+v, %v; want 4 of 9 bought", got, err)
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
	want := []string{"trades 30 days"}
	for _, interval := range candles.Intervals {
		want = append(want, "candles_"+interval.Name+" 1 year")
	}
	for _, part := range []string{"1m", "15m", "1h", "1d"} {
		want = append(want, "buys_"+part+" 1 year")
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
