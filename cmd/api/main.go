// Command api runs the exchange's public HTTP server.
package main

import (
	"context"

	"crypto-exchange/internal/api"
	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/platform"
)

func main() { platform.Main("api", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	addr := s.Settings.Addr("HTTP_ADDR")
	databaseURL := s.Settings.Required("DATABASE_URL")
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}

	db, err := platform.OpenPostgres(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	s.ServeHTTP(ctx, addr, api.NewHandler(api.Deps{
		Log: s.Log, Metrics: s.Metrics, Tracer: s.Tracer,
		PingDB:   db.Ping,
		Identity: identity.New(db),
	}))
	return db.Close, nil
}
