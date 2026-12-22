//go:build integration

package accounts

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/testkit"
)

const usdt = fixed.USDTScale

// outbox collects the commands that would go to Kafka.
type outbox struct {
	mu   sync.Mutex
	sent []*exchangev1.Command
	err  error
}

func (o *outbox) publish(_ context.Context, cmd *exchangev1.Command) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.err != nil {
		return o.err
	}
	o.sent = append(o.sent, cmd)
	return nil
}

func newUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash, verified_at)
		VALUES (gen_random_uuid() || '@example.com', 'x', now()) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDeposit_SendsOneCommand(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{}
	user := newUser(t, pool)

	d, err := New(pool, out.publish, nil).Deposit(t.Context(), user, 100*usdt, "key-1")
	if err != nil {
		t.Fatal(err)
	}

	if len(out.sent) != 1 {
		t.Fatalf("sent %d commands, want 1", len(out.sent))
	}
	cmd := out.sent[0]
	if cmd.GetUserId() != user.String() || cmd.GetDeposit().GetDepositId() != d.ID.String() || cmd.GetDeposit().GetAmount() != 100*usdt {
		t.Errorf("command = %v", cmd)
	}
	if d.Status != "pending" {
		t.Errorf("status = %s, want pending: only the engine completes a deposit", d.Status)
	}
}

func TestDeposit_ALimitHoldsForParallelRequests(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{}
	user, other := newUser(t, pool), newUser(t, pool)
	s := New(pool, out.publish, nil)

	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			_, err := s.Deposit(t.Context(), user, 10_000*usdt, uuid.New().String())
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrDailyLimit) {
				t.Errorf("error = %v, want ErrDailyLimit", err)
			}
		})
	}
	wg.Wait()

	if n := accepted.Load(); n != 5 || len(out.sent) != 5 {
		t.Errorf("%d deposits accepted and %d sent, want 5", n, len(out.sent))
	}
	if _, err := s.Deposit(t.Context(), other, 10_000*usdt, "k"); err != nil {
		t.Errorf("another user was limited too: %v", err)
	}
	// Tomorrow the limit starts again.
	s.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if _, err := s.Deposit(t.Context(), user, 10_000*usdt, "tomorrow"); err != nil {
		t.Errorf("tomorrow: %v", err)
	}
}

func TestDeposit_RepeatingAKeyReturnsTheFirstDeposit(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{}
	user := newUser(t, pool)
	s := New(pool, out.publish, nil)

	ids := make(chan uuid.UUID, 8)
	var wg sync.WaitGroup
	for range cap(ids) {
		wg.Go(func() {
			d, err := s.Deposit(t.Context(), user, 5*usdt, "same")
			if err != nil {
				t.Error(err)
			}
			ids <- d.ID
		})
	}
	wg.Wait()
	close(ids)
	first := <-ids
	for id := range ids {
		if id != first {
			t.Errorf("got deposit %s and %s for one key", first, id)
		}
	}
	if _, err := s.Deposit(t.Context(), user, 6*usdt, "same"); !errors.Is(err, ErrKeyReused) {
		t.Errorf("another amount: error = %v, want ErrKeyReused", err)
	}
	// The key belongs to one user only.
	if d, err := s.Deposit(t.Context(), newUser(t, pool), 5*usdt, "same"); err != nil || d.ID == first {
		t.Errorf("another user got %v, %v", d.ID, err)
	}
}

func TestDeposit_CanBeRepeatedAfterKafkaFailed(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{err: errors.New("kafka is down")}
	user := newUser(t, pool)
	s := New(pool, out.publish, nil)
	if _, err := s.Deposit(t.Context(), user, 5*usdt, "k"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}

	out.err = nil
	if _, err := s.Deposit(t.Context(), user, 5*usdt, "k"); err != nil {
		t.Fatal(err)
	}
	if len(out.sent) != 1 {
		t.Errorf("sent %d commands, want 1", len(out.sent))
	}
}

func TestDeposit_ChecksTheAmount(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{}
	user := newUser(t, pool)
	for _, amount := range []fixed.USDT{-1, 0, 10_000*usdt + 1} {
		if _, err := New(pool, out.publish, nil).Deposit(t.Context(), user, amount, "k"); !errors.Is(err, ErrDepositAmount) {
			t.Errorf("%s: error = %v, want ErrDepositAmount", amount, err)
		}
	}
	if len(out.sent) != 0 {
		t.Errorf("sent %v", out.sent)
	}
}
