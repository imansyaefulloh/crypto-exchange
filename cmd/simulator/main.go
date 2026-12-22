// Command simulator invents the market: index prices, and bots that trade.
package main

import (
	"context"
	"time"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/simulator"
)

func main() { platform.Main("simulator", run) }

func run(ctx context.Context, s *platform.Service) (func(), error) {
	brokers := s.Settings.Required("KAFKA_BROKERS")
	topics := platform.NewTopics(s.Settings.Optional("TOPIC_PREFIX"))
	engineAddr := s.Settings.Addr("ENGINE_ADDR")
	token := s.Settings.Required("SERVICE_TOKEN")
	// The same seed gives the same prices. 0 means different ones every time.
	seed := s.Settings.OptionalInt("SIMULATION_SEED", 0)
	if err := s.Settings.Err(); err != nil {
		return nil, err
	}
	if seed == 0 {
		seed = int(time.Now().UnixNano())
	}
	s.Log.InfoContext(ctx, "simulation", "seed", seed)

	kafka, err := platform.NewKafka(brokers)
	if err != nil {
		return nil, err
	}
	engineConn, err := platform.DialGRPC(engineAddr, token)
	if err != nil {
		kafka.Close()
		return nil, err
	}
	starts := map[string]fixed.Price{}
	for _, m := range markets.Default() {
		starts[m.Symbol] = m.IndexPrice
	}
	publish := func(ctx context.Context, cmd *exchangev1.Command) error {
		return platform.Publish(ctx, kafka, topics.Commands, cmd)
	}
	prices := simulator.NewPublisher(s.Log, exchangev1.NewEngineQueryServiceClient(engineConn), publish, starts, uint64(seed)) //nolint:gosec // any number is a good seed
	s.Group.Go(func() error { return prices.Run(ctx) })
	return func() {
		_ = engineConn.Close()
		kafka.Close()
	}, nil
}
