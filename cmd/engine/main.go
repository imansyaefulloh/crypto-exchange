// Command engine decides all balances, orders, and trades.
package main

import (
	"context"
	"time"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
)

func main() { platform.Main("engine", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	brokers := s.Settings.Required("KAFKA_BROKERS")
	topics := platform.NewTopics(s.Settings.Optional("TOPIC_PREFIX"))
	grpcAddr := s.Settings.Addr("GRPC_ADDR")
	token := s.Settings.Required("SERVICE_TOKEN")
	snapshotSeconds := s.Settings.OptionalInt("SNAPSHOT_SECONDS", 60)
	snapshotDir := s.Settings.Required("SNAPSHOT_DIR")
	// Local demos use a few minutes. Stop the engine normally before changing it,
	// so that it doesn't repeat old commands with a new interval.
	fundingMinutes := s.Settings.OptionalInt("FUNDING_MINUTES", 480)
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}

	client, err := platform.NewKafka(brokers)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	if err := platform.EnsureTopics(ctx, client, topics); err != nil {
		return nil, err
	}

	all := markets.Default()
	for i := range all {
		all[i].FundingEvery = int64(fundingMinutes) * time.Minute.Milliseconds()
	}
	r := runner.New(runner.Config{
		Brokers: brokers, Topics: topics, Markets: all,
		Store: runner.Store{Dir: snapshotDir}, SnapshotEvery: time.Duration(snapshotSeconds) * time.Second,
		Log: s.Log, Tracer: s.Tracer, Metrics: s.Metrics,
	})
	srv := platform.NewGRPCServer(token)
	exchangev1.RegisterEngineQueryServiceServer(srv, runner.QueryServer{Runner: r})
	s.ServeGRPC(ctx, grpcAddr, srv)
	s.Group.Go(func() error { return r.Run(ctx) })
	return nil, nil
}
