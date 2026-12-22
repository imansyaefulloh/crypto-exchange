//go:build integration

// Package testkit starts real databases and brokers in Docker for tests.
package testkit

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// PostgresImage must stay the same as the image in deploy/compose.yml.
const PostgresImage = "timescale/timescaledb:2.32.3-pg18"

// Starting a container takes seconds, so the tests of one package share one.
// Docker removes it soon after the test program ends.
var sharedPostgres = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, err := postgres.Run(ctx, PostgresImage, postgres.BasicWaitStrategies())
	if err != nil {
		return "", fmt.Errorf("start postgres: %w", err)
	}
	return c.ConnectionString(ctx, "sslmode=disable")
})

var databaseCount atomic.Int64

// Postgres returns a new, empty database with every migration applied. Each
// test gets its own, so tests can run in parallel.
func Postgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	adminURL, err := sharedPostgres()
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("test_%d", databaseCount.Add(1))
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	owner, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()

	db := stdlib.OpenDBFromPool(owner)
	defer func() { _ = db.Close() }()
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(migrationsDir()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// The tests get the same limited rights as the real services, so a missing
	// permission fails here and not on the server.
	query := u.Query()
	query.Set("role", "exchange_app")
	u.RawQuery = query.Encode()
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Owner returns a connection to the database of pool with all rights, like the
// one that migrations use.
func Owner(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	config := pool.Config()
	delete(config.ConnConfig.RuntimeParams, "role")
	owner, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	return owner
}

func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../db/migrations")
}
