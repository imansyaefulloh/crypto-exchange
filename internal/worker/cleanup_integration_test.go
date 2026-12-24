//go:build integration

package worker

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/simulator"
	"crypto-exchange/internal/testkit"
)

const cleanUp = `CALL clean_up_bot_records(0, '{"keep": "24 hours"}')`

// list returns the first column of a query as texts.
func (x *exchange) list(sql string, args ...any) []string {
	x.t.Helper()
	rows, err := x.pool.Query(x.t.Context(), sql, args...)
	if err != nil {
		x.t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		x.t.Fatal(err)
	}
	return all
}

// checkEntries adds up all entries, like the worker does every hour.
func (x *exchange) checkEntries(when string) {
	x.t.Helper()
	if problems, err := ledger.Verify(x.t.Context(), x.pool); err != nil || len(problems) > 0 {
		x.t.Errorf("after %s, the entries are wrong: %q, %v", when, problems, err)
	}
	x.checkLedger(when)
}

func TestCleanUp_OnlyOldRecordsOfBots(t *testing.T) {
	t.Parallel()
	const buy, sell = exchangev1.Side_SIDE_BUY, exchangev1.Side_SIDE_SELL
	x := newExchange(t)
	owner := testkit.Owner(t, x.pool)
	maker, noise := simulator.MakerID, simulator.NoiseID
	x.now = time.Now().Add(-25 * time.Hour).UnixMilli()
	x.apply(depositCommand(maker, uuid.New(), 20_000_000_000))
	x.apply(depositCommand(noise, uuid.New(), 20_000_000_000))
	ana := x.trader(10_000_000_000)

	x.limit(maker, sell, 600_000, 100)
	x.limit(noise, buy, 600_000, 10)
	x.limit(ana, buy, 600_000, 20) // The other side of this trade is a bot.
	x.limit(noise, buy, 600_000, 30)
	x.limit(maker, buy, 599_000, 50) // Is still open after a day.
	x.limit(noise, sell, 599_000, 10)
	x.now = time.Now().Add(-23 * time.Hour).UnixMilli()
	x.limit(noise, buy, 600_000, 5)
	x.checkEntries("trading")

	ofAna := `SELECT x FROM (
		SELECT 'order ' || o::text AS x FROM orders o WHERE user_id = $1
		UNION ALL SELECT 'fill ' || f::text FROM fills f WHERE user_id = $1
		UNION ALL SELECT 'entry ' || e::text || t::text FROM ledger_entries e JOIN ledger_transactions t ON t.id = e.transaction_id
			WHERE t.id IN (SELECT transaction_id FROM ledger_entries JOIN ledger_accounts a ON a.id = account_id WHERE a.name LIKE 'user:' || $1::text || ':%')
	) all_of_them ORDER BY x`
	balances := `SELECT name || ' ' || balance FROM ledger_accounts ORDER BY name`
	anaBefore, balancesBefore := x.list(ofAna, ana), x.list(balances)
	if len(anaBefore) < 6 {
		t.Fatalf("ana has only %q", anaBefore)
	}

	for _, run := range []string{"the first cleanup", "the second cleanup"} {
		if _, err := owner.Exec(t.Context(), cleanUp); err != nil {
			t.Fatal(err)
		}
		if got := x.list(ofAna, ana); !slices.Equal(got, anaBefore) {
			t.Errorf("%s changed what belongs to ana:\n%q\nwant\n%q", run, got, anaBefore)
		}
		if got := x.list(balances); !slices.Equal(got, balancesBefore) {
			t.Errorf("%s changed balances:\n%q\nwant\n%q", run, got, balancesBefore)
		}
		x.checkEntries(run)

		// Only the trade of the last 24 hours is left. It has two sides.
		if got := x.list(`SELECT qty::text FROM fills JOIN users u ON u.id = user_id WHERE is_bot`); !slices.Equal(got, []string{"5", "5"}) {
			t.Errorf("after %s, bots have fills of %q", run, got)
		}
		// The sell order of the maker was filled again lately, and its buy order is open.
		if got := x.list(`SELECT side || ' ' || o.qty || ' ' || status FROM orders o JOIN users u ON u.id = user_id WHERE is_bot ORDER BY 1`); !slices.Equal(got, []string{"buy 5 filled", "buy 50 partially_filled", "sell 100 partially_filled"}) {
			t.Errorf("after %s, bots have the orders %q", run, got)
		}
		// Of the old ones without a user, one for each reason has the sum of all. The
		// second trade is new.
		if got := x.list(`SELECT reason FROM ledger_transactions t WHERE NOT EXISTS (
			SELECT FROM ledger_entries JOIN ledger_accounts a ON a.id = account_id WHERE transaction_id = t.id AND a.name LIKE 'user:' || $1::text || ':%') ORDER BY 1`, ana); !slices.Equal(got, []string{"deposit", "insurance_seed", "trade", "trade"}) {
			t.Errorf("after %s, the transactions of bots are %q", run, got)
		}
	}

	x.now = time.Now().UnixMilli()
	x.limit(ana, sell, 599_000, 20)
	x.checkEntries("more trading")
}

func TestCleanUp_RunsEveryHourAndOnlyAsTheOwner(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	got := x.list(`SELECT schedule_interval::text || ' ' || (config ->> 'keep') FROM timescaledb_information.jobs WHERE proc_name = 'clean_up_bot_records'`)
	if !slices.Equal(got, []string{"01:00:00 24 hours"}) {
		t.Errorf("jobs = %q", got)
	}
	// The services still can't delete anything from the ledger.
	if _, err := x.pool.Exec(t.Context(), cleanUp); err == nil {
		t.Error("a service may clean up")
	}
	// A wrong setting must not delete what is new.
	if _, err := testkit.Owner(t, x.pool).Exec(t.Context(), `CALL clean_up_bot_records(0, '{"keep": "1 hour"}')`); err == nil {
		t.Error("records of the last 24 hours can be deleted")
	}
}

func TestTrades_AreCompressedAfterADay(t *testing.T) {
	t.Parallel()
	x := newExchange(t)
	got := x.list(`SELECT config ->> 'compress_after' FROM timescaledb_information.jobs WHERE proc_name = 'policy_compression' AND hypertable_name = 'trades'`)
	if !slices.Equal(got, []string{"1 day"}) {
		t.Errorf("rules = %q", got)
	}
	// The worker may be late after a long pause. It must still be able to save.
	owner := testkit.Owner(t, x.pool)
	pauseJobs(t, owner)
	at := time.Now().UTC().Add(-80 * time.Hour)
	ana, ben := x.trader(1).String(), x.trader(1).String()
	x.tradeAt(ana, ben, 1, 500, 9, exchangev1.Side_SIDE_SELL, at)
	if _, err := owner.Exec(t.Context(), `SELECT compress_chunk(c, if_not_compressed => true) FROM show_chunks('trades', older_than => INTERVAL '1 day') c`); err != nil {
		t.Fatal(err)
	}
	x.tradeAt(ana, ben, 2, 700, 1, exchangev1.Side_SIDE_BUY, at.Add(time.Second))
	if got := x.list(`SELECT price::text FROM trades ORDER BY trade_id`); !slices.Equal(got, []string{"500", "700"}) {
		t.Errorf("trades = %q", got)
	}
}
