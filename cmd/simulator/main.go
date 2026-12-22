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
	grpcAddr := s.Settings.Addr("GRPC_ADDR")
	apiAddr := s.Settings.Addr("API_ADDR")
	token := s.Settings.Required("SERVICE_TOKEN")
	// The same seed gives the same prices. Without one, they are different every time.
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
	apiConn, err := platform.DialGRPC(apiAddr, token)
	if err != nil {
		_ = engineConn.Close()
		kafka.Close()
		return nil, err
	}
	starts := map[string]fixed.Price{}
	var all []simulator.Market
	for _, m := range markets.Default() {
		all = append(all, simulator.Market{Symbol: m.Symbol, MaxQty: m.MaxQty})
		starts[m.Symbol] = m.IndexPrice
	}
	publish := func(ctx context.Context, cmd *exchangev1.Command) error {
		return platform.Publish(ctx, kafka, topics.Commands, cmd)
	}
	engine := exchangev1.NewEngineQueryServiceClient(engineConn)
	gateway := exchangev1.NewOrderGatewayServiceClient(apiConn)
	board, scenarios, counter := &simulator.Board{}, &simulator.Scenarios{}, &simulator.Counter{}
	randomSeed := uint64(seed) //nolint:gosec // any number is a good seed
	prices := simulator.NewPublisher(s.Log, engine, publish, starts, randomSeed, board, scenarios)
	funder := simulator.NewFunder(s.Log, engine, publish, all)
	maker := simulator.NewMaker(s.Log, gateway, board, all, counter)
	noise := simulator.NewNoise(s.Log, gateway, board, all, randomSeed, counter)
	srv := platform.NewGRPCServer(token)
	exchangev1.RegisterSimulatorControlServiceServer(srv, simulator.Control{Scenarios: scenarios, Bots: counter})
	s.ServeGRPC(ctx, grpcAddr, srv)
	s.Group.Go(func() error { return prices.Run(ctx) })
	s.Group.Go(func() error {
		funder.WaitUntilReady(ctx, simulator.MakerID, simulator.NoiseID)
		s.Group.Go(func() error { return maker.Run(ctx) })
		s.Group.Go(func() error { return noise.Run(ctx) })
		return funder.Run(ctx, simulator.MakerID, simulator.NoiseID)
	})
	return func() {
		_ = apiConn.Close()
		_ = engineConn.Close()
		kafka.Close()
	}, nil
}
