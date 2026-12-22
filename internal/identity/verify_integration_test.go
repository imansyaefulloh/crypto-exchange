//go:build integration

package identity

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/gen/db"
	"crypto-exchange/internal/testkit"
)

func registerUser(t *testing.T, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	if err := New(pool, nil).Register(t.Context(), email, password); err != nil {
		t.Fatal(err)
	}
	user, err := db.New(pool).GetUserByEmail(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func newToken(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, kind string) string {
	t.Helper()
	token, err := CreateToken(t.Context(), db.New(pool), id, kind)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func isVerified(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	t.Helper()
	user, err := db.New(pool).GetUser(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return user.VerifiedAt != nil
}

func TestVerifyEmail_WorksOnceEvenWhenRequestsRace(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	id := registerUser(t, pool, "ana@example.com")
	token := newToken(t, pool, id, EmailVerify)

	var succeeded atomic.Int32
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			switch err := New(pool, nil).VerifyEmail(t.Context(), token); {
			case err == nil:
				succeeded.Add(1)
			case !errors.Is(err, ErrInvalidToken):
				t.Errorf("error = %v, want ErrInvalidToken", err)
			}
		})
	}
	wg.Wait()

	if n := succeeded.Load(); n != 1 {
		t.Errorf("%d requests succeeded, want 1", n)
	}
	if !isVerified(t, pool, id) {
		t.Error("the user isn't verified")
	}
}

func TestVerifyEmail_RejectsBadTokens(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	id := registerUser(t, pool, "ana@example.com")
	replaced := newToken(t, pool, id, EmailVerify)
	expired := newToken(t, pool, id, EmailVerify)
	if _, err := pool.Exec(t.Context(), `UPDATE email_tokens SET expires_at = now()`); err != nil {
		t.Fatal(err)
	}
	reset := newToken(t, pool, id, EmailReset)

	for name, token := range map[string]string{
		"empty": "", "unknown": "ABC", "replaced": replaced, "expired": expired, "reset link": reset,
	} {
		if err := New(pool, nil).VerifyEmail(t.Context(), token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: error = %v, want ErrInvalidToken", name, err)
		}
	}
	if isVerified(t, pool, id) {
		t.Error("a bad token verified the user")
	}
}

func TestResendVerification_AnswersTheSameForEveryone(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	registerUser(t, pool, "new@example.com")
	done := registerUser(t, pool, "done@example.com")
	if err := New(pool, nil).VerifyEmail(t.Context(), newToken(t, pool, done, EmailVerify)); err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{"New@example.com", "done@example.com", "nobody@example.com"} {
		if err := New(pool, nil).ResendVerification(t.Context(), email); err != nil {
			t.Errorf("%s: error = %v, want nil", email, err)
		}
	}

	// Two from registering, and one new one for the unverified user.
	if got := jobs(t, pool); len(got) != 3 {
		t.Errorf("email jobs = %v, want 3", got)
	}
}
