//go:build integration

package ledger

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/testkit"
)

func moved(entries ...*exchangev1.LedgerEntry) *exchangev1.MoneyMoved {
	return &exchangev1.MoneyMoved{Reason: "test", Entries: entries}
}

func entry(account string, amount int64) *exchangev1.LedgerEntry {
	return &exchangev1.LedgerEntry{Account: account, Amount: amount}
}

func record(t *testing.T, pool *pgxpool.Pool, offset int64, index int32, m *exchangev1.MoneyMoved) error {
	t.Helper()
	return pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		return Record(t.Context(), db.New(tx), offset, index, time.Now(), m)
	})
}

func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Errorf("%s: error = %v, want code %s", what, err, code)
	}
}

const (
	checkViolation   = "23514"
	uniqueViolation  = "23505"
	permissionDenied = "42501"
)

func TestRecord_KeepsBalances(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	if err := record(t, pool, 1, 0, moved(entry("faucet", -10), entry("ana", 7), entry("fees", 3))); err != nil {
		t.Fatal(err)
	}
	if err := record(t, pool, 1, 1, moved(entry("ana", -2), entry("fees", 2))); err != nil {
		t.Fatal(err)
	}
	for account, want := range map[string]int64{"faucet": -10, "ana": 5, "fees": 5} {
		got, err := db.New(pool).LedgerBalance(t.Context(), account)
		if err != nil || got != want {
			t.Errorf("%s = %d, %v; want %d", account, got, err, want)
		}
		var sum int64
		if err := pool.QueryRow(t.Context(), `SELECT sum(amount) FROM ledger_entries e
			JOIN ledger_accounts a ON a.id = e.account_id WHERE a.name = $1`, account).Scan(&sum); err != nil || sum != want {
			t.Errorf("entries of %s add up to %d, %v; want %d", account, sum, err, want)
		}
	}
}

func TestRecord_DatabaseRefusesUnbalancedMoney(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	wantCode(t, "too much", record(t, pool, 1, 0, moved(entry("a", -10), entry("b", 11))), checkViolation)
	wantCode(t, "one side", record(t, pool, 1, 0, moved(entry("a", 10))), checkViolation)
	wantCode(t, "no entries", record(t, pool, 1, 0, moved()), checkViolation)
	wantCode(t, "zero", record(t, pool, 1, 0, moved(entry("a", 0), entry("b", 0))), checkViolation)

	var rows int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM ledger_transactions").Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d transactions were saved, %v; want none", rows, err)
	}
}

func TestRecord_RefusesTheSameEventTwice(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	m := moved(entry("a", -1), entry("b", 1))
	if err := record(t, pool, 7, 2, m); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "repeat", record(t, pool, 7, 2, m), uniqueViolation)
	if got, _ := db.New(pool).LedgerBalance(t.Context(), "b"); got != 1 {
		t.Errorf("balance = %d after a refused repeat, want 1", got)
	}
}

func TestLedger_ServicesCannotRewriteHistory(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t) // Uses the same role as the real services.
	if err := record(t, pool, 1, 0, moved(entry("a", -1), entry("b", 1))); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"UPDATE ledger_entries SET amount = 5",
		"DELETE FROM ledger_entries",
		"UPDATE ledger_transactions SET reason = 'x'",
		"DELETE FROM ledger_transactions",
		"DELETE FROM ledger_accounts",
		"TRUNCATE ledger_entries",
	} {
		_, err := pool.Exec(t.Context(), sql)
		wantCode(t, sql, err, permissionDenied)
	}
}
