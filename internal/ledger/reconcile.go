package ledger

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// Compare checks the ledger against the balances that the engine had right
// after one command. The ledger must already contain that command. It returns a
// description of every difference and never changes anything.
func Compare(ctx context.Context, pool *pgxpool.Pool, engine *exchangev1.GetBalancesResponse) ([]string, error) {
	rows, err := db.New(pool).BalancesAt(ctx, engine.GetCommandOffset())
	if err != nil {
		return nil, fmt.Errorf("read balances: %w", err)
	}
	type pair struct{ ledger, engine int64 }
	accounts := map[string]pair{}
	var sum int64
	for _, row := range rows {
		accounts[row.Name] = pair{ledger: row.Balance}
		sum += row.Balance
	}
	for _, e := range engine.GetBalances() {
		p := accounts[e.GetAccount()]
		p.engine = e.GetAmount()
		accounts[e.GetAccount()] = p
	}

	var problems []string
	if sum != 0 {
		problems = append(problems, fmt.Sprintf("all balances add up to %d, not 0", sum))
	}
	for _, name := range slices.Sorted(maps.Keys(accounts)) {
		if p := accounts[name]; p.ledger != p.engine {
			problems = append(problems, fmt.Sprintf("%s: ledger %d, engine %d", name, p.ledger, p.engine))
		}
	}

	// A profit that somebody has taken is still missing in the open positions on
	// the other side. Together they are always zero.
	var unrealized int64
	for _, o := range engine.GetOpenInterest() {
		unrealized += o.GetUnrealizedPnl()
		if o.GetLong() != o.GetShort() {
			problems = append(problems, fmt.Sprintf("%s: %d lots long, %d short", o.GetSymbol(), o.GetLong(), o.GetShort()))
		}
	}
	if clearing := accounts[clearingAccount].ledger; clearing != unrealized {
		problems = append(problems, fmt.Sprintf("%s: ledger %d, open positions %d", clearingAccount, clearing, unrealized))
	}
	return problems, nil
}

const clearingAccount = "house:pnl_clearing"

// Verify adds up every entry and compares the result with the stored balances.
// It reads the complete history, so run it rarely.
func Verify(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := db.New(pool).WrongBalances(ctx)
	if err != nil {
		return nil, fmt.Errorf("add up entries: %w", err)
	}
	slices.SortFunc(rows, func(a, b db.WrongBalancesRow) int { return cmp.Compare(a.Name, b.Name) })
	var problems []string
	for _, row := range rows {
		problems = append(problems, fmt.Sprintf("%s: balance %d, entries %d", row.Name, row.Balance, row.Entries))
	}
	return problems, nil
}
