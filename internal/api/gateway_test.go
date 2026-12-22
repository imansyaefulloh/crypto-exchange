package api

import (
	"context"
	"net"
	"testing"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/trading"
)

// fakeBots knows one bot: ana.
type fakeBots struct {
	err   error
	calls chan string // what was asked, and in which trace
}

func (f fakeBots) CheckBot(_ context.Context, id uuid.UUID) error {
	if id != ana {
		return trading.ErrNotABot
	}
	return nil
}

func (f fakeBots) say(ctx context.Context, what string) error {
	f.calls <- what + " " + trace.SpanContextFromContext(ctx).TraceID().String()
	return f.err
}

func (f fakeBots) PlaceForBot(ctx context.Context, _ uuid.UUID, p *exchangev1.PlaceOrder) (uuid.UUID, error) {
	return orderID, f.say(ctx, "place "+p.GetSymbol())
}

func (f fakeBots) ReplaceQuotes(ctx context.Context, _ uuid.UUID, r *exchangev1.ReplaceQuotes) error {
	return f.say(ctx, "replace "+r.GetSymbol())
}

func (f fakeBots) Cancel(ctx context.Context, _, id uuid.UUID) error {
	return f.say(ctx, "cancel "+id.String())
}

// newGateway starts a real gRPC server and returns a client with this token.
func newGateway(t *testing.T, bots fakeBots, token string) (exchangev1.OrderGatewayServiceClient, *Feed) {
	t.Helper()
	d := testDeps()
	feed := newFeed(d.Log, &recorder{}, d.Trading, d.Accounts, d.Candles)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := platform.NewGRPCServer("right")
	exchangev1.RegisterOrderGatewayServiceServer(srv, NewGateway(d, bots, feed))
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	conn, err := platform.DialGRPC(ln.Addr().String(), token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return exchangev1.NewOrderGatewayServiceClient(conn), feed
}

func placeAs(user string) *exchangev1.PlaceOrderRequest {
	return &exchangev1.PlaceOrderRequest{UserId: user, Order: &exchangev1.PlaceOrder{Symbol: "BTC"}}
}

func TestGateway_OnlyBotsWithTheToken(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, token, user string
		want              codes.Code
	}{
		{"a bot", "right", ana.String(), codes.OK},
		{"no token", "", ana.String(), codes.Unauthenticated},
		{"a wrong token", "wrong", ana.String(), codes.Unauthenticated},
		{"a normal user", "right", ben.String(), codes.PermissionDenied},
		{"nonsense", "right", "ana", codes.InvalidArgument},
	} {
		client, _ := newGateway(t, fakeBots{calls: make(chan string, 9)}, tt.token)
		ctx := t.Context()
		_, place := client.PlaceOrder(ctx, placeAs(tt.user))
		_, cancel := client.CancelOrder(ctx, &exchangev1.CancelOrderRequest{UserId: tt.user, OrderId: orderID.String()})
		_, replace := client.ReplaceQuotes(ctx, &exchangev1.ReplaceQuotesRequest{UserId: tt.user, Quotes: &exchangev1.ReplaceQuotes{}})
		stream, err := client.StreamAccount(ctx, &exchangev1.StreamAccountRequest{UserId: tt.user})
		if err == nil {
			_, err = stream.Recv()
		}
		for method, err := range map[string]error{"place": place, "cancel": cancel, "replace": replace, "stream": err} {
			if status.Code(err) != tt.want {
				t.Errorf("%s, %s: got %v, want %v", tt.name, method, err, tt.want)
			}
		}
	}
}

func TestGateway_ExplainsErrors(t *testing.T) {
	t.Parallel()
	for want, err := range map[codes.Code]error{
		codes.NotFound: trading.ErrMarket, codes.InvalidArgument: trading.ErrPrice, codes.Unavailable: trading.ErrUnavailable,
	} {
		client, _ := newGateway(t, fakeBots{err: err, calls: make(chan string, 1)}, "right")
		if _, got := client.PlaceOrder(t.Context(), placeAs(ana.String())); status.Code(got) != want {
			t.Errorf("%v became %v, want %v", err, got, want)
		}
	}
}

func TestGateway_PassesTheTraceOn(t *testing.T) { // Not parallel: it changes a global setting.
	otel.SetTextMapPropagator(propagation.TraceContext{})
	bots := fakeBots{calls: make(chan string, 1)}
	client, _ := newGateway(t, bots, "right")
	traceID := trace.TraceID{1, 2, 3}
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: trace.SpanID{4}, TraceFlags: trace.FlagsSampled}))
	if _, err := client.PlaceOrder(ctx, placeAs(ana.String())); err != nil {
		t.Fatal(err)
	}
	if got := <-bots.calls; got != "place BTC "+traceID.String() {
		t.Errorf("got %q, want the trace %s", got, traceID)
	}
}

func TestGateway_StreamsTheAccountAfterChanges(t *testing.T) {
	t.Parallel()
	client, feed := newGateway(t, fakeBots{}, "right")
	stream, err := client.StreamAccount(t.Context(), &exchangev1.StreamAccountRequest{UserId: ana.String()})
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan *exchangev1.StreamAccountResponse)
	go func() {
		for {
			a, err := stream.Recv()
			if err != nil {
				close(received)
				return
			}
			received <- a
		}
	}()
	next := func(wait time.Duration) *exchangev1.StreamAccountResponse {
		select {
		case a := <-received:
			return a
		case <-time.After(wait):
			return nil
		}
	}
	if a := next(5 * time.Second); a.GetAvailable() != 1_500_000 {
		t.Fatalf("the first account is %v", a)
	}
	if a := next(3 * flushEvery); a != nil {
		t.Error("the account was sent again without a change")
	}
	feed.watch(ben.String())
	if a := next(2 * flushEvery); a != nil {
		t.Error("a change of another account was sent")
	}
	for range 20 { // These come as one or two messages.
		feed.watch(ana.String())
	}
	if next(5*time.Second) == nil {
		t.Error("the change was not sent")
	}
	extra := 0
	for next(3*flushEvery) != nil {
		extra++
	}
	if extra > 1 {
		t.Errorf("20 changes caused %d messages", extra+1)
	}
}
