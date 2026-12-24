package simulator

import (
	"context"
	"errors"
	"maps"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

// Counter counts the successful requests of each bot.
type Counter struct {
	mu     sync.Mutex
	counts map[string]int64
}

func (c *Counter) add(bot string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == nil {
		c.counts = map[string]int64{}
	}
	c.counts[bot]++
}

func (c *Counter) all() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.counts)
}

// Control answers the API, which has checked who is asking.
type Control struct {
	exchangev1.UnimplementedSimulatorControlServiceServer
	Scenarios *Scenarios
	Bots      *Counter
}

// StartScenario starts a crash, a pump, or a calm phase.
func (c Control) StartScenario(_ context.Context, req *exchangev1.StartScenarioRequest) (*exchangev1.StartScenarioResponse, error) {
	switch err := c.Scenarios.Start(req.GetScenario()); {
	case errors.Is(err, ErrRunning):
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, ErrTooFar):
		return nil, status.Error(codes.OutOfRange, err.Error())
	case err != nil:
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &exchangev1.StartScenarioResponse{}, nil
}

// GetStatus returns what is happening now.
func (c Control) GetStatus(context.Context, *exchangev1.GetStatusRequest) (*exchangev1.GetStatusResponse, error) {
	name, elapsed, total := c.Scenarios.Status()
	return &exchangev1.GetStatusResponse{
		Scenario: name, ElapsedSeconds: int32(elapsed.Seconds()), TotalSeconds: int32(total.Seconds()), BotRequests: c.Bots.all(),
	}, nil
}
