//go:build integration

package admin

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/testkit"
)

type fakeSimulator struct{ err error }

func (f fakeSimulator) StartScenario(context.Context, *exchangev1.StartScenarioRequest, ...grpc.CallOption) (*exchangev1.StartScenarioResponse, error) {
	return &exchangev1.StartScenarioResponse{}, f.err
}

func (f fakeSimulator) GetStatus(context.Context, *exchangev1.GetStatusRequest, ...grpc.CallOption) (*exchangev1.GetStatusResponse, error) {
	return &exchangev1.GetStatusResponse{Scenario: "crash"}, f.err
}

func addUser(t *testing.T, pool *pgxpool.Pool, email string, verified bool) (id uuid.UUID) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash, verified_at)
		VALUES ($1, 'x', CASE WHEN $2 THEN now() END) RETURNING id`, email, verified).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRunning_AsksTheSimulator(t *testing.T) {
	t.Parallel()
	if got, err := New(nil, fakeSimulator{}).Running(t.Context()); err != nil || got.GetScenario() != "crash" {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := New(nil, fakeSimulator{status.Error(codes.Unavailable, "")}).Running(t.Context()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
}

func TestStartScenario_RemembersOnlyWhatStarted(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	ana := addUser(t, pool, "ana@example.com", true)
	for _, tt := range []struct {
		err, want error
	}{
		{nil, nil},
		{status.Error(codes.FailedPrecondition, ""), ErrRunning},
		{status.Error(codes.OutOfRange, ""), ErrTooFar},
		{status.Error(codes.InvalidArgument, ""), ErrScenario},
		{status.Error(codes.Unavailable, ""), ErrUnavailable},
	} {
		if err := New(pool, fakeSimulator{tt.err}).StartScenario(t.Context(), ana, "crash"); !errors.Is(err, tt.want) {
			t.Errorf("got %v, want %v", err, tt.want)
		}
	}
	got, err := New(pool, fakeSimulator{}).Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Actions) != 1 || got.Actions[0].AdminID != ana || got.Actions[0].Action != "crash" || got.Actions[0].CreatedAt.IsZero() {
		t.Errorf("actions = %+v, want one crash by ana", got.Actions)
	}
}

func TestGrant_OnlyTheOwnerOfTheDatabaseCan(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	addUser(t, pool, "ana@example.com", true)
	addUser(t, pool, "new@example.com", false)

	// The services connect like this. They can't do it, not even by accident.
	if err := Grant(t.Context(), pool, "ana@example.com"); err == nil {
		t.Error("the role of the services may grant admin rights")
	}
	owner := testkit.Owner(t, pool)
	for email, want := range map[string]error{
		" Ana@Example.com ": nil, "new@example.com": ErrNoUser, "nobody@example.com": ErrNoUser, "market-maker@bots.invalid": ErrNoUser,
	} {
		if err := Grant(t.Context(), owner, email); !errors.Is(err, want) {
			t.Errorf("Grant(%q) = %v, want %v", email, err, want)
		}
	}
	var admins int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE is_admin`).Scan(&admins); err != nil || admins != 1 {
		t.Errorf("%d admins, %v; want 1", admins, err)
	}
}
