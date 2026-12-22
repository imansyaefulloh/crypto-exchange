// Command engine decides all balances, orders, and trades.
package main

import (
	"context"

	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/platform"
)

func main() { platform.Main("engine", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	brokers := s.Settings.Required("KAFKA_BROKERS")
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}

	client, err := platform.NewKafka(brokers)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	if err := platform.EnsureTopics(ctx, client, platform.DefaultTopics); err != nil {
		return nil, err
	}

	r := runner.New(engine.New(), brokers, platform.DefaultTopics, s.Log, s.Tracer)
	s.Group.Go(func() error { return r.Run(ctx) })
	return nil, nil
}
