package platform

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const tokenHeader = "authorization"

// NewGRPCServer returns a server that answers only callers with the token.
func NewGRPCServer(token string) *grpc.Server {
	return grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
			if err := checkToken(ctx, token); err != nil {
				return nil, err
			}
			return next(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
			if err := checkToken(stream.Context(), token); err != nil {
				return err
			}
			return next(srv, stream)
		}),
	)
}

func checkToken(ctx context.Context, want string) error {
	md, _ := metadata.FromIncomingContext(ctx)
	got := md.Get(tokenHeader)
	// A normal comparison stops at the first wrong byte. An attacker could
	// measure that and guess the token one byte at a time.
	if want == "" || len(got) != 1 || subtle.ConstantTimeCompare([]byte(got[0]), []byte(want)) != 1 {
		return status.Error(codes.Unauthenticated, "wrong service token")
	}
	return nil
}

// ServeGRPC serves until ctx is cancelled, then lets current calls finish.
func ServeGRPC(ctx context.Context, ln net.Listener, srv *grpc.Server, timeout time.Duration) error {
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		force := time.AfterFunc(timeout, srv.Stop)
		defer force.Stop()
		srv.GracefulStop()
	})
	err := srv.Serve(ln)
	if !stop() {
		<-stopped
	}
	return err
}

// ServeGRPC adds a gRPC server to the service.
func (s *Service) ServeGRPC(ctx context.Context, addr string, srv *grpc.Server) {
	s.Group.Go(func() error {
		var lc net.ListenConfig
		ln, err := lc.Listen(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("open port: %w", err)
		}
		s.Log.InfoContext(ctx, "listening for gRPC", "addr", ln.Addr().String())
		return ServeGRPC(ctx, ln, srv, shutdownTimeout)
	})
}

// DialGRPC prepares a connection that sends the token with every call. It
// connects when it is first used, and again whenever the server comes back.
func DialGRPC(addr, token string) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(addr,
		// The connection isn't encrypted: it never leaves Docker's network.
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(serviceToken(token)),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}
	return conn, nil
}

type serviceToken string

func (t serviceToken) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{tokenHeader: string(t)}, nil
}

func (serviceToken) RequireTransportSecurity() bool { return false }
