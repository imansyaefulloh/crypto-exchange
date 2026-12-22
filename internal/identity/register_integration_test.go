//go:build integration

package identity

import (
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"crypto-exchange/internal/testkit"
)

const password = "a long password"

func jobs(t *testing.T, db *pgxpool.Pool) []string {
	t.Helper()
	var kinds []string
	err := db.QueryRow(t.Context(),
		`SELECT coalesce(array_agg(kind ORDER BY id), '{}') FROM email_jobs`).Scan(&kinds)
	if err != nil {
		t.Fatal(err)
	}
	return kinds
}

func TestRegister_SavesAnUnverifiedUserAndAnEmailJob(t *testing.T) {
	t.Parallel()
	db := testkit.Postgres(t)

	if err := New(db, nil).Register(t.Context(), "Ana@Example.com", password); err != nil {
		t.Fatal(err)
	}

	var hash string
	var verified bool
	err := db.QueryRow(t.Context(), `SELECT password_hash, verified_at IS NOT NULL FROM users
		WHERE email = 'ana@example.com'`).Scan(&hash, &verified)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := checkPassword(password, hash); !ok {
		t.Error("the stored hash doesn't match the password")
	}
	if verified {
		t.Error("a new user is already verified")
	}
	if got := jobs(t, db); len(got) != 1 || got[0] != "verify" {
		t.Errorf("email jobs = %v, want [verify]", got)
	}
}

func TestRegister_TellsOnlyTheOwnerAboutAnExistingAccount(t *testing.T) {
	t.Parallel()
	db := testkit.Postgres(t)
	s := New(db, nil)
	if err := s.Register(t.Context(), "ana@example.com", password); err != nil {
		t.Fatal(err)
	}

	// The caller sees no difference. The owner gets an email instead.
	if err := s.Register(t.Context(), "ANA@example.com", "another password"); err != nil {
		t.Errorf("second Register() error = %v, want nil", err)
	}

	if got := jobs(t, db); len(got) != 2 || got[1] != "already_registered" {
		t.Errorf("email jobs = %v, want [verify already_registered]", got)
	}
	var hash string
	if err := db.QueryRow(t.Context(), `SELECT password_hash FROM users WHERE NOT is_bot`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if ok, _ := checkPassword(password, hash); !ok {
		t.Error("registering again changed the password")
	}
}

func TestRegister_CreatesOneUserWhenRequestsRace(t *testing.T) {
	t.Parallel()
	db := testkit.Postgres(t)
	s := New(db, nil)

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := s.Register(t.Context(), "ana@example.com", password); err != nil {
				t.Errorf("Register() error = %v", err)
			}
		})
	}
	wg.Wait()

	var users int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE NOT is_bot`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Errorf("got %d users, want 1", users)
	}
}

func TestRegister_SavesNothingWhenTheEmailJobFails(t *testing.T) {
	t.Parallel()
	db := testkit.Postgres(t)
	if _, err := db.Exec(t.Context(), `SET LOCAL ROLE NONE; DROP TABLE email_jobs`); err != nil {
		t.Fatal(err)
	}

	if err := New(db, nil).Register(t.Context(), "ana@example.com", password); err == nil {
		t.Fatal("Register() error = nil, want an error")
	}

	var users int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE NOT is_bot`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 0 {
		t.Errorf("got %d users, want none", users)
	}
}

func TestRegister_ReportsInvalidInput(t *testing.T) {
	t.Parallel()
	s := New(testkit.Postgres(t), nil)
	if err := s.Register(t.Context(), "not an email", password); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("error = %v, want ErrInvalidEmail", err)
	}
	if err := s.Register(t.Context(), "ana@example.com", "short"); !errors.Is(err, ErrPasswordLength) {
		t.Errorf("error = %v, want ErrPasswordLength", err)
	}
}
