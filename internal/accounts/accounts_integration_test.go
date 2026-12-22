//go:build integration

package accounts

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"google.golang.org/grpc"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/testkit"
)

type fakeEngine struct {
	exchangev1.EngineQueryServiceClient
	asked string
	err   error
}

func (f *fakeEngine) GetAccount(_ context.Context, in *exchangev1.GetAccountRequest, _ ...grpc.CallOption) (*exchangev1.GetAccountResponse, error) {
	f.asked = in.GetUserId()
	return &exchangev1.GetAccountResponse{Available: 70, InOrders: 30}, f.err
}

func TestBalance_AsksTheEngine(t *testing.T) {
	t.Parallel()
	user, engine := uuid.New(), &fakeEngine{}
	s := New(nil, nil, engine)

	b, err := s.Balance(t.Context(), user)
	if err != nil || engine.asked != user.String() || b.Available != 70 || b.InOrders != 30 {
		t.Errorf("balance %+v, error %v, asked for %s", b, err, engine.asked)
	}

	engine.err = errors.New("connection refused")
	if _, err := s.Balance(t.Context(), user); !errors.Is(err, ErrUnavailable) {
		t.Errorf("error = %v, want ErrUnavailable", err)
	}
}

func TestDeposits_ShowsOnlyYourOwnNewestFirst(t *testing.T) {
	t.Parallel()
	pool, out := testkit.Postgres(t), &outbox{}
	ana, ben := newUser(t, pool), newUser(t, pool)
	s := New(pool, out.publish, nil)
	for i, user := range []uuid.UUID{ana, ben, ana} {
		if _, err := s.Deposit(t.Context(), user, fixed.USDT(i+1)*usdt, "key"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := s.Deposits(t.Context(), ana, uuid.Max())
	if err != nil || len(rows) != 2 || rows[0].Amount != 3*usdt || rows[1].Amount != 1*usdt {
		t.Fatalf("deposits %+v, error %v; want 3 and 1 USDT", rows, err)
	}
	if next, err := s.Deposits(t.Context(), ana, rows[0].ID); err != nil || len(next) != 1 {
		t.Errorf("the next page has %d rows, error %v; want 1", len(next), err)
	}
}
