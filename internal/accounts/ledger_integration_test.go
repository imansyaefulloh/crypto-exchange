//go:build integration

package accounts

import (
	"context"
	"math"
	"testing"
	"time"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/testkit"
)

func TestLedger_PagesStayStableWhileNewEntriesArrive(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	ana, ben := newUser(t, pool).String(), newUser(t, pool)
	var offset int64
	pay := func(user string, amount int64) {
		t.Helper()
		offset++
		err := ledger.Record(t.Context(), db.New(pool), offset, 0, time.Now(), &exchangev1.MoneyMoved{
			Reason: "deposit", Entries: []*exchangev1.LedgerEntry{
				{Account: "house:faucet", Amount: -amount}, {Account: "user:" + user + ":wallet", Amount: amount},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range int64(PageSize + 10) {
		pay(ana, 1) // Somebody else's money must never show up.
		pay(ben.String(), i+1)
	}
	s := New(pool, nil, nil)

	first, err := s.Ledger(t.Context(), ben, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	pay(ben.String(), 1000)
	second, err := s.Ledger(t.Context(), ben, first[len(first)-1].ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(first) != PageSize || len(second) != 10 {
		t.Fatalf("pages have %d and %d entries, want %d and 10", len(first), len(second), PageSize)
	}
	want := int64(PageSize + 10)
	for _, e := range append(first, second...) {
		if e.Amount != want {
			t.Fatalf("amount %d where %d should be: an entry was repeated or skipped", e.Amount, want)
		}
		want--
	}
}

func TestLedger_ReadsOnlyTheEntriesOfTheUser(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	ana := newUser(t, pool)
	// The bots make thousands of entries per hour, and an open wallet asks
	// every two seconds. Reading them all would soon take longer than that.
	if _, err := testkit.Owner(t, pool).Exec(t.Context(), `
		WITH bot AS (INSERT INTO ledger_accounts (name, balance) VALUES ('user:bot:wallet', 0), ('house:faucet', 0) RETURNING id),
		tx AS (INSERT INTO ledger_transactions (command_offset, event_index, reason, created_at)
			SELECT n, 0, 'trade', now() FROM generate_series(1, 5000) n RETURNING id)
		INSERT INTO ledger_entries (transaction_id, account_id, amount)
		SELECT tx.id, bot.id, CASE WHEN bot.id = (SELECT min(id) FROM bot) THEN 1 ELSE -1 END FROM tx CROSS JOIN bot`); err != nil {
		t.Fatal(err)
	}
	if _, err := testkit.Owner(t, pool).Exec(t.Context(), `ANALYZE ledger_entries, ledger_accounts, ledger_transactions`); err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := db.New(tx).ListLedgerEntries(t.Context(), db.ListLedgerEntriesParams{Account: "user:" + ana.String() + ":wallet", Before: math.MaxInt64, PageSize: PageSize})
	if err != nil || len(rows) != 0 {
		t.Fatalf("%d entries, error %v; want none", len(rows), err)
	}

	var read int64
	if err := tx.QueryRow(t.Context(), `SELECT seq_tup_read + idx_tup_fetch FROM pg_stat_xact_user_tables WHERE relname = 'ledger_entries'`).Scan(&read); err != nil {
		t.Fatal(err)
	}
	// A few are fine: the database looks at both ends of an index to make its plan.
	if read > 20 {
		t.Errorf("the database read %d entries of others", read)
	}
}
