// Command api runs the exchange's public HTTP server.
package main

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/admin"
	"crypto-exchange/internal/api"
	"crypto-exchange/internal/candles"
	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/ratelimit"
	"crypto-exchange/internal/trading"
)

// publishTimeout limits how long a user waits for Kafka.
const publishTimeout = 5 * time.Second

func main() { platform.Main("api", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	addr := s.Settings.Addr("HTTP_ADDR")
	databaseURL := s.Settings.Required("DATABASE_URL")
	brokers := s.Settings.Required("KAFKA_BROKERS")
	topics := platform.NewTopics(s.Settings.Optional("TOPIC_PREFIX"))
	engineAddr := s.Settings.Addr("ENGINE_ADDR")
	simulatorAddr := s.Settings.Addr("SIMULATOR_ADDR")
	token := s.Settings.Required("SERVICE_TOKEN")
	grpcAddr := s.Settings.Addr("GRPC_ADDR")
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
	kafka, err := platform.NewKafka(brokers)
	if err != nil {
		db.Close()
		return nil, err
	}
	engineConn, err := platform.DialGRPC(engineAddr, token)
	if err != nil {
		kafka.Close()
		db.Close()
		return nil, err
	}
	simulatorConn, err := platform.DialGRPC(simulatorAddr, token)
	if err != nil {
		_ = engineConn.Close()
		kafka.Close()
		db.Close()
		return nil, err
	}
	engine := exchangev1.NewEngineQueryServiceClient(engineConn)
	publish := func(ctx context.Context, cmd *exchangev1.Command) error {
		ctx, cancel := context.WithTimeout(ctx, publishTimeout)
		defer cancel()
		return platform.Publish(ctx, kafka, topics.Commands, cmd)
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	orders := trading.New(db, rdb, publish, engine)
	deps := api.Deps{
		Log: s.Log, Metrics: s.Metrics, Tracer: s.Tracer,
		PingDB:    db.Ping,
		Identity:  identity.New(db, rdb),
		Accounts:  accounts.New(db, publish, engine),
		Trading:   orders,
		Candles:   candles.New(db),
		Admin:     admin.New(db, exchangev1.NewSimulatorControlServiceClient(simulatorConn)),
		PublicURL: publicURL,
		Limiter:   ratelimit.New(rdb, limitScale), TrustedProxies: trustedProxies,
	}
	hub, feed := api.NewLive(deps)
	deps.Live, deps.SessionsChanged = hub, hub.CheckSessions
	s.Group.Go(func() error { return hub.Run(ctx) })
	s.Group.Go(func() error { return feed.Run(ctx, brokers, topics) })
	srv := platform.NewGRPCServer(token)
	exchangev1.RegisterOrderGatewayServiceServer(srv, api.NewGateway(deps, orders, feed))
	s.ServeGRPC(ctx, grpcAddr, srv)
	s.ServeHTTP(ctx, addr, api.NewHandler(deps))
	return func() {
		hub.Close()
		_ = simulatorConn.Close()
		_ = engineConn.Close()
		kafka.Close()
		db.Close()
		_ = rdb.Close()
	}, nil
}
