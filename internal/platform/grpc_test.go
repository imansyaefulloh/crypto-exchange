package platform

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
)

type fakeEngine struct {
	exchangev1.UnimplementedEngineQueryServiceServer
}

func (fakeEngine) GetAccount(context.Context, *exchangev1.GetAccountRequest) (*exchangev1.GetAccountResponse, error) {
	return &exchangev1.GetAccountResponse{Available: 5}, nil
}

func TestGRPC_NeedsTheServiceToken(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewGRPCServer("the-right-token")
	exchangev1.RegisterEngineQueryServiceServer(srv, fakeEngine{})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- ServeGRPC(ctx, ln, srv, time.Second) }()

	for token, want := range map[string]codes.Code{
		"the-right-token": codes.OK, "wrong": codes.Unauthenticated, "": codes.Unauthenticated,
	} {
		conn, err := DialGRPC(ln.Addr().String(), token)
		if err != nil {
			t.Fatal(err)
		}
		_, err = exchangev1.NewEngineQueryServiceClient(conn).GetAccount(t.Context(), &exchangev1.GetAccountRequest{})
		if status.Code(err) != want {
			t.Errorf("token %q: error = %v, want %v", token, err, want)
		}
		_ = conn.Close()
	}

	stop()
	if err := <-done; err != nil {
		t.Errorf("ServeGRPC() = %v after a normal stop", err)
	}
}
