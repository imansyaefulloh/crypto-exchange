//go:build integration

package accounts

import (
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
