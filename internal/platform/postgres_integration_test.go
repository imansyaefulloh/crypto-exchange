//go:build integration

package platform_test

import (
	"context"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

func TestOpenPostgres_PingFollowsTheDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	db, err := postgres.Run(ctx, testkit.PostgresImage, postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, db)
	if err != nil {
		t.Fatalf("start database: %v", err)
	}
	url, err := db.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	pool, err := platform.OpenPostgres(ctx, url)
	if err != nil {
		t.Fatalf("OpenPostgres() error = %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Errorf("Ping() with the database running: %v", err)
	}

	if err := db.Stop(ctx, nil); err != nil {
		t.Fatalf("stop database: %v", err)
	}
	pingCtx, cancelPing := context.WithTimeout(ctx, 2*time.Second)
	defer cancelPing()
	if err := pool.Ping(pingCtx); err == nil {
		t.Error("Ping() with the database stopped: error = nil, want an error")
	}
}
