package api

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

type botService interface {
	CheckBot(ctx context.Context, userID uuid.UUID) error
	PlaceForBot(ctx context.Context, bot uuid.UUID, p *exchangev1.PlaceOrder) (uuid.UUID, error)
	ReplaceQuotes(ctx context.Context, bot uuid.UUID, r *exchangev1.ReplaceQuotes) error
	Cancel(ctx context.Context, userID, orderID uuid.UUID) error
}

// gateway takes orders from our bots over gRPC. The server around it has
// already checked the service token.
type gateway struct {
	exchangev1.UnimplementedOrderGatewayServiceServer
	log      *slog.Logger
	trading  botService
	accounts accountsService
	feed     *Feed
}

// NewGateway returns the gRPC service for bots.
func NewGateway(d Deps, bots botService, feed *Feed) exchangev1.OrderGatewayServiceServer {
	return gateway{log: d.Log, trading: bots, accounts: d.Accounts, feed: feed}
}

func (g gateway) PlaceOrder(ctx context.Context, req *exchangev1.PlaceOrderRequest) (*exchangev1.PlaceOrderResponse, error) {
	bot, err := g.bot(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if req.GetOrder() == nil {
		return nil, status.Error(codes.InvalidArgument, "the order is missing")
	}
	id, err := g.trading.PlaceForBot(ctx, bot, req.GetOrder())
	if err != nil {
		return nil, g.fail(ctx, err)
	}
	return &exchangev1.PlaceOrderResponse{OrderId: id.String()}, nil
}

func (g gateway) CancelOrder(ctx context.Context, req *exchangev1.CancelOrderRequest) (*exchangev1.CancelOrderResponse, error) {
	bot, err := g.bot(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetOrderId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "bad order id")
	}
	if err := g.trading.Cancel(ctx, bot, id); err != nil {
		return nil, g.fail(ctx, err)
	}
	return &exchangev1.CancelOrderResponse{}, nil
}

func (g gateway) ReplaceQuotes(ctx context.Context, req *exchangev1.ReplaceQuotesRequest) (*exchangev1.ReplaceQuotesResponse, error) {
	bot, err := g.bot(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if req.GetQuotes() == nil {
		return nil, status.Error(codes.InvalidArgument, "the quotes are missing")
	}
	if err := g.trading.ReplaceQuotes(ctx, bot, req.GetQuotes()); err != nil {
		return nil, g.fail(ctx, err)
	}
	return &exchangev1.ReplaceQuotesResponse{}, nil
}

// StreamAccount sends the account now, and again soon after every change.
func (g gateway) StreamAccount(req *exchangev1.StreamAccountRequest, stream grpc.ServerStreamingServer[exchangev1.StreamAccountResponse]) error {
	ctx := stream.Context()
	bot, err := g.bot(ctx, req.GetUserId())
	if err != nil {
		return err
	}
	changed, stop := g.feed.follow(bot.String())
	defer stop()
	for {
		b, err := g.accounts.Balance(ctx, bot)
		if err != nil {
			return g.fail(ctx, err)
		}
		if err := stream.Send(&exchangev1.StreamAccountResponse{Available: int64(b.Available), InOrders: int64(b.InOrders), Positions: b.Positions}); err != nil {
			return err
		}
		// Many changes in a short time are sent as one.
		select {
		case <-ctx.Done():
			return nil
		case <-g.feed.done:
			return status.Error(codes.Unavailable, "the server is stopping")
		case <-time.After(flushEvery):
		}
		select {
		case <-ctx.Done():
			return nil
		case <-g.feed.done:
			return status.Error(codes.Unavailable, "the server is stopping")
		case <-changed:
		}
	}
}

// bot returns the id of a bot, or an error for everybody else.
func (g gateway) bot(ctx context.Context, userID string) (uuid.UUID, error) {
	id, err := uuid.Parse(userID)
	if err != nil {
		return uuid.UUID{}, status.Error(codes.InvalidArgument, "bad user id")
	}
	if err := g.trading.CheckBot(ctx, id); err != nil {
		return uuid.UUID{}, g.fail(ctx, err)
	}
	return id, nil
}

func (g gateway) fail(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, trading.ErrNotABot):
		return status.Error(codes.PermissionDenied, "only bots may use this service")
	case errors.Is(err, trading.ErrMarket):
		return status.Error(codes.NotFound, "no such market")
	case errors.Is(err, trading.ErrOrder), errors.Is(err, trading.ErrPrice), errors.Is(err, trading.ErrQuantity):
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if ctx.Err() == nil {
		g.log.ErrorContext(ctx, "bot request failed", "error", err)
	}
	return status.Error(codes.Unavailable, "try again later")
}
