// Package admin controls the simulation and remembers who did what.
package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
)

var (
	// ErrRunning means that another scenario hasn't ended yet.
	ErrRunning = errors.New("a scenario is already running")
	// ErrScenario means that there is no such scenario.
	ErrScenario = errors.New("unknown scenario")
	// ErrUnavailable means that the simulator can't be reached.
	ErrUnavailable = errors.New("simulator is unavailable")
	// ErrNoUser means that nobody with a verified email has this address.
	ErrNoUser = errors.New("no verified user has this email")
)

// Service carries out the wishes of admins. It doesn't check who is asking.
type Service struct {
	db        *pgxpool.Pool
	simulator exchangev1.SimulatorControlServiceClient
}

// New returns the admin service.
func New(pool *pgxpool.Pool, simulator exchangev1.SimulatorControlServiceClient) *Service {
	return &Service{db: pool, simulator: simulator}
}

// StartScenario starts a crash, a pump, or a calm phase.
func (s *Service) StartScenario(ctx context.Context, adminID uuid.UUID, scenario string) error {
	// The note is written first and kept only if the scenario starts. So there
	// is never a crash that nobody is responsible for.
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := db.New(tx).SaveAdminAction(ctx, db.SaveAdminActionParams{AdminID: adminID, Action: scenario}); err != nil {
			return fmt.Errorf("save admin action: %w", err)
		}
		_, err := s.simulator.StartScenario(ctx, &exchangev1.StartScenarioRequest{Scenario: scenario})
		switch status.Code(err) {
		case codes.OK:
			return nil
		case codes.FailedPrecondition:
			return ErrRunning
		case codes.InvalidArgument:
			return ErrScenario
		}
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	})
	return err
}

// Status is what an admin sees.
type Status struct {
	Simulator *exchangev1.GetStatusResponse
	Actions   []db.AdminAction // newest first
}

// Status returns the state of the simulation and the latest actions.
func (s *Service) Status(ctx context.Context) (Status, error) {
	now, err := s.simulator.GetStatus(ctx, &exchangev1.GetStatusRequest{})
	if err != nil {
		return Status{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	actions, err := db.New(s.db).ListAdminActions(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("list admin actions: %w", err)
	}
	return Status{Simulator: now, Actions: actions}, nil
}

// Grant makes a user an admin. It needs the owner of the database, so the
// services can't do this.
func Grant(ctx context.Context, pool *pgxpool.Pool, email string) error {
	n, err := db.New(pool).GrantAdmin(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return fmt.Errorf("grant admin: %w", err)
	}
	if n == 0 {
		return ErrNoUser
	}
	return nil
}
