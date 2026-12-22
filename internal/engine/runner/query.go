package runner

import (
	"context"

	"google.golang.org/grpc/codes"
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
		for _, u := range a.Uses {
			resp.Markets = append(resp.Markets, &exchangev1.MarketUse{Symbol: u.Symbol, Leverage: u.Leverage, OpenOrders: int32(u.OpenOrders)}) //nolint:gosec // at most 100
		}
		for _, p := range a.Positions {
			resp.Positions = append(resp.Positions, &exchangev1.Position{
				Symbol: p.Symbol, Size: int64(p.Size), EntryPrice: int64(p.Entry), MarkPrice: int64(p.Mark), Margin: int64(p.Margin),
				UnrealizedPnl: int64(p.PnL), LiquidationPrice: int64(p.Liquidation), Leverage: p.Leverage,
				TakeProfit: int64(p.TakeProfit), StopLoss: int64(p.StopLoss), Closing: p.Closing,
			})
		}
	})
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}
	return resp, nil
}

// Balances is what GetBalances returns for one engine.
func Balances(e *engine.Engine) *exchangev1.GetBalancesResponse {
	resp := &exchangev1.GetBalancesResponse{CommandOffset: e.Offset(), Balances: e.Balances()}
	for _, o := range e.OpenInterest() {
		resp.OpenInterest = append(resp.OpenInterest, &exchangev1.OpenInterest{
			Symbol: o.Symbol, Long: int64(o.Long), Short: int64(o.Short), UnrealizedPnl: int64(o.PnL),
		})
	}
	return resp
}

// GetBalances returns what every ledger account should contain.
func (s QueryServer) GetBalances(ctx context.Context, _ *exchangev1.GetBalancesRequest) (*exchangev1.GetBalancesResponse, error) {
	var resp *exchangev1.GetBalancesResponse
	err := s.Runner.Query(ctx, func(e *engine.Engine) { resp = Balances(e) })
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}
	return resp, nil
}

// GetMarkets returns all markets.
func (s QueryServer) GetMarkets(ctx context.Context, _ *exchangev1.GetMarketsRequest) (*exchangev1.GetMarketsResponse, error) {
	var views []engine.MarketView
	if err := s.Runner.Query(ctx, func(e *engine.Engine) { views = e.MarketViews() }); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	resp := &exchangev1.GetMarketsResponse{}
	for _, m := range views {
		resp.Markets = append(resp.Markets, &exchangev1.Market{
			Symbol: m.Symbol, PriceDecimals: m.PriceDecimals, QtyDecimals: m.QtyDecimals,
			MaxQty: int64(m.MaxQty), MaxLeverage: m.MaxLeverage, DefaultLeverage: m.DefaultLeverage,
			Maintenance: int64(m.Maintenance), MakerFee: int64(m.MakerFee), TakerFee: int64(m.TakerFee),
			LiquidationFee: int64(m.LiquidationFee), IndexPrice: int64(m.Index), MarkPrice: int64(m.Mark), LastPrice: int64(m.Last),
			FundingRate: int64(m.FundingRate), NextFundingMs: m.NextFunding,
		})
	}
	return resp, nil
}

// maxDepth is the largest number of prices that anyone can ask for.
const maxDepth = 100

// GetBook returns the best prices of one market.
func (s QueryServer) GetBook(ctx context.Context, req *exchangev1.GetBookRequest) (*exchangev1.GetBookResponse, error) {
	resp := &exchangev1.GetBookResponse{}
	var bids, asks []engine.Level
	var ok bool
	err := s.Runner.Query(ctx, func(e *engine.Engine) {
		resp.CommandOffset = e.Offset()
		bids, asks, ok = e.Book(req.GetSymbol(), min(max(int(req.GetDepth()), 0), maxDepth))
	})
	if err != nil {
		return nil, status.FromContextError(err).Err()
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "no such market")
	}
	resp.Bids, resp.Asks = bookLevels(bids), bookLevels(asks)
	return resp, nil
}

func bookLevels(levels []engine.Level) []*exchangev1.BookLevel {
	out := make([]*exchangev1.BookLevel, 0, len(levels))
	for _, l := range levels {
		out = append(out, &exchangev1.BookLevel{Price: int64(l.Price), Qty: int64(l.Qty)})
	}
	return out
}
