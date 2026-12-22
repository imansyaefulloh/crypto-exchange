//go:build integration

package ledger

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/testkit"
)

func corrupt(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	// Only the owner of the database can do this, not our services.
	if _, err := pool.Exec(t.Context(), "SET LOCAL ROLE NONE; SET LOCAL session_replication_role = replica; "+sql); err != nil {
		t.Fatal(err)
	}
}

func problems(t *testing.T, pool *pgxpool.Pool, offset int64, balances ...*exchangev1.LedgerEntry) []string {
	t.Helper()
	return compare(t, pool, &exchangev1.GetBalancesResponse{CommandOffset: offset, Balances: balances})
}

func compare(t *testing.T, pool *pgxpool.Pool, engine *exchangev1.GetBalancesResponse) []string {
	t.Helper()
	found, err := Compare(t.Context(), pool, engine)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestCompare_UsesTheSameMomentOnBothSides(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	for offset, amount := range map[int64]int64{1: 10, 2: 20, 3: 40} {
		if err := record(t, pool, offset, 0, moved(entry("house:faucet", -amount), entry("ana", amount))); err != nil {
			t.Fatal(err)
		}
	}

	if got := problems(t, pool, 3, entry("ana", 70), entry("house:faucet", -70)); len(got) != 0 {
		t.Errorf("equal balances: %q", got)
	}
	// The ledger has moved on since the engine answered. That is normal.
	if got := problems(t, pool, 2, entry("ana", 30), entry("house:faucet", -30)); len(got) != 0 {
		t.Errorf("older engine answer: %q", got)
	}
	want := []string{"ana: ledger 70, engine 71", "ben: ledger 0, engine 5"}
	if got := problems(t, pool, 3, entry("ana", 71), entry("ben", 5), entry("house:faucet", -70)); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := problems(t, pool, 3, entry("house:faucet", -70)); !slices.Equal(got, []string{"ana: ledger 70, engine 0"}) {
		t.Errorf("account missing in the engine: %q", got)
	}
}

func TestCompare_ChecksOpenPositions(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	if err := record(t, pool, 1, 0, moved(entry(clearingAccount, -10), entry("ana", 10))); err != nil {
		t.Fatal(err)
	}
	answer := func(long, short, pnl int64) *exchangev1.GetBalancesResponse {
		return &exchangev1.GetBalancesResponse{
			CommandOffset: 1, Balances: []*exchangev1.LedgerEntry{entry(clearingAccount, -10), entry("ana", 10)},
			OpenInterest: []*exchangev1.OpenInterest{{Symbol: "BTC", Long: 5, Short: 5, UnrealizedPnl: -30}, {Symbol: "ETH", Long: long, Short: short, UnrealizedPnl: pnl}},
		}
	}
	if got := compare(t, pool, answer(7, 7, 20)); len(got) != 0 {
		t.Errorf("healthy positions: %q", got)
	}
	want := []string{"ETH: 8 lots long, 7 short", "house:pnl_clearing: ledger -10, open positions -9"}
	if got := compare(t, pool, answer(8, 7, 21)); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestVerify_FindsChangedHistory(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	if err := record(t, pool, 1, 0, moved(entry("house:faucet", -10), entry("ana", 10))); err != nil {
		t.Fatal(err)
	}
	if got, err := Verify(t.Context(), pool); err != nil || len(got) != 0 {
		t.Fatalf("healthy ledger: %q, %v", got, err)
	}

	corrupt(t, pool, "UPDATE ledger_entries SET amount = 11 WHERE amount = 10")
	if got, err := Verify(t.Context(), pool); err != nil || !slices.Equal(got, []string{"ana: balance 10, entries 11"}) {
		t.Errorf("changed entry: %q, %v", got, err)
	}

	corrupt(t, pool, "UPDATE ledger_accounts SET balance = 11 WHERE name = 'ana'")
	if got := problems(t, pool, 1, entry("ana", 11), entry("house:faucet", -10)); !slices.Equal(got, []string{"all balances add up to 1, not 0"}) {
		t.Errorf("money from nowhere: %q", got)
	}
}
