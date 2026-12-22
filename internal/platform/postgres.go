package platform

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenPostgres prepares a pool of reusable database connections. The caller
// must close it.
//
// It checks the URL but doesn't connect yet. A service can therefore start
// before its database, and recovers by itself when the database comes back.
func OpenPostgres(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	return pool, nil
}
