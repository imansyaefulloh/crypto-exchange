// Package accounts handles fake deposits and shows users their money.
package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// Limits on fake money. Without them one visitor could move the whole market.
const (
	MaxDeposit      fixed.USDT = 10_000 * fixed.USDTScale
	maxDailyDeposit fixed.USDT = 50_000 * fixed.USDTScale
)

var (
	// ErrDepositAmount means the amount is zero, negative, or too large.
	ErrDepositAmount = errors.New("deposit amount out of range")
	// ErrDailyLimit means the user has deposited enough today.
	ErrDailyLimit = errors.New("daily deposit limit reached")
	// ErrKeyReused means an idempotency key came back with other values.
	ErrKeyReused = errors.New("idempotency key used for another request")
	// ErrUnavailable means the engine can't be reached. Repeating the request
	// with the same key is safe.
	ErrUnavailable = errors.New("engine is unavailable")
)

// Service handles the money of users.
type Service struct {
	db      *pgxpool.Pool
	publish func(context.Context, *exchangev1.Command) error
	engine  exchangev1.EngineQueryServiceClient
	now     func() time.Time
}

// New returns a service that sends commands to the engine with publish
// and asks it questions through engine.
func New(pool *pgxpool.Pool, publish func(context.Context, *exchangev1.Command) error, engine exchangev1.EngineQueryServiceClient) *Service {
	return &Service{db: pool, publish: publish, engine: engine, now: time.Now}
}

// Deposit asks the engine to add fake money. The result is pending: only the
// engine can complete it. Repeating a key returns the first deposit.
func (s *Service) Deposit(ctx context.Context, userID uuid.UUID, amount fixed.USDT, key string) (db.Deposit, error) {
	if amount <= 0 || amount > MaxDeposit {
		return db.Deposit{}, ErrDepositAmount
	}
	var d db.Deposit
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) (err error) {
		d, err = s.saveDeposit(ctx, db.New(tx), userID, amount, key)
		return err
	})
	if err != nil {
		return db.Deposit{}, err
	}
	if d.Status != "pending" {
		return d, nil
	}
	// A repeated request sends the command again, in case the first attempt
	// failed here. The engine ignores a deposit id that it already knows.
	err = s.publish(ctx, &exchangev1.Command{UserId: userID.String(), Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: d.ID.String(), Amount: d.Amount},
	}})
	if err != nil {
		return db.Deposit{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return d, nil
}

func (s *Service) saveDeposit(ctx context.Context, q *db.Queries, userID uuid.UUID, amount fixed.USDT, key string) (db.Deposit, error) {
	// Two requests at the same time would both see room under the limit. This
	// lock makes the second one wait for the first.
	if _, err := q.LockUser(ctx, userID); err != nil {
		return db.Deposit{}, fmt.Errorf("lock user: %w", err)
	}

	d, err := q.GetDepositByKey(ctx, db.GetDepositByKeyParams{UserID: userID, IdempotencyKey: key})
	if err == nil {
		if d.Amount != int64(amount) {
			return db.Deposit{}, ErrKeyReused
		}
		return d, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.Deposit{}, fmt.Errorf("find deposit: %w", err)
	}

	today := s.now().UTC().Truncate(24 * time.Hour)
	total, err := q.DepositedSince(ctx, db.DepositedSinceParams{UserID: userID, Since: today})
	if err != nil {
		return db.Deposit{}, fmt.Errorf("add up deposits: %w", err)
	}
	if total > int64(maxDailyDeposit-amount) {
		return db.Deposit{}, ErrDailyLimit
	}
	d, err = q.CreateDeposit(ctx, db.CreateDepositParams{UserID: userID, IdempotencyKey: key, Amount: int64(amount)})
	if err != nil {
		return db.Deposit{}, fmt.Errorf("save deposit: %w", err)
	}
	return d, nil
}
