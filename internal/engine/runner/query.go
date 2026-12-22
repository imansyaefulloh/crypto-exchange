package runner

import (
	"context"

	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
)

// Query lets f read the engine between two batches of commands. Only one
// goroutine ever touches the engine, so it needs no locks. f must be quick and
// must not keep references to the engine's data.
func (r *Runner) Query(ctx context.Context, f func(*engine.Engine)) error {
	done := make(chan struct{})
	select {
	case r.queries <- func() { f(r.engine); close(done) }:
		<-done
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// QueryServer answers gRPC calls about the engine.
type QueryServer struct {
	exchangev1.UnimplementedEngineQueryServiceServer
	Runner *Runner
}

// GetAccount returns the money of one user.
func (s QueryServer) GetAccount(ctx context.Context, req *exchangev1.GetAccountRequest) (*exchangev1.GetAccountResponse, error) {
	resp := &exchangev1.GetAccountResponse{}
	err := s.Runner.Query(ctx, func(e *engine.Engine) {
		a := e.Account(req.GetUserId())
		resp.CommandOffset = e.Offset()
		resp.Available, resp.InOrders = int64(a.Available), int64(a.InOrders)
	})
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}
	return resp, nil
}

// GetBalances returns what every ledger account should contain.
func (s QueryServer) GetBalances(ctx context.Context, _ *exchangev1.GetBalancesRequest) (*exchangev1.GetBalancesResponse, error) {
	resp := &exchangev1.GetBalancesResponse{}
	err := s.Runner.Query(ctx, func(e *engine.Engine) {
		resp.CommandOffset, resp.Balances = e.Offset(), e.Balances()
	})
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}
	return resp, nil
}
