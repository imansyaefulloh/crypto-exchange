// Command api runs the exchange's public HTTP server.
package main

import (
	"context"

	"github.com/redis/go-redis/v9"

	"crypto-exchange/internal/api"
	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/ratelimit"
)

func main() { platform.Main("api", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	addr := s.Settings.Addr("HTTP_ADDR")
	databaseURL := s.Settings.Required("DATABASE_URL")
	redisAddr := s.Settings.Addr("REDIS_ADDR")
	publicURL := s.Settings.Origin("PUBLIC_URL")
	trustedProxies := s.Settings.Networks("TRUSTED_PROXIES")
	limitScale := s.Settings.OptionalInt("RATE_LIMIT_SCALE", 1)
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}

	db, err := platform.OpenPostgres(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	s.ServeHTTP(ctx, addr, api.NewHandler(api.Deps{
		Log: s.Log, Metrics: s.Metrics, Tracer: s.Tracer,
		PingDB:    db.Ping,
		Identity:  identity.New(db, rdb),
		PublicURL: publicURL,
		Limiter:   ratelimit.New(rdb, limitScale), TrustedProxies: trustedProxies,
	}))
	return func() {
		db.Close()
		_ = rdb.Close()
	}, nil
}
