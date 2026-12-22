//go:build integration

package identity

import (
	"errors"
	"testing"

	"crypto-exchange/internal/testkit"
)

const newPassword = "a brand new password"

func TestResetPassword_ReplacesThePasswordAndEndsEverySession(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	s := New(pool, testkit.Redis(t))
	id := registerUser(t, pool, "ana@example.com")
	old, err := s.Login(t.Context(), "ana@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	token := newToken(t, pool, id, EmailReset)

	if err := s.ResetPassword(t.Context(), token, newPassword); err != nil {
		t.Fatal(err)
	}

	if _, err := s.UserBySession(t.Context(), old); !errors.Is(err, ErrNoSession) {
		t.Errorf("old session: error = %v, want ErrNoSession", err)
	}
	if _, err := s.Login(t.Context(), "ana@example.com", password); !errors.Is(err, ErrBadLogin) {
		t.Errorf("old password: error = %v, want ErrBadLogin", err)
	}
	if _, err := s.Login(t.Context(), "ana@example.com", newPassword); err != nil {
		t.Errorf("new password: %v", err)
	}
	// Opening the link proved that the inbox belongs to this user.
	if !isVerified(t, pool, id) {
		t.Error("the user isn't verified after a reset")
	}
	if err := s.ResetPassword(t.Context(), token, newPassword); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("second use: error = %v, want ErrInvalidToken", err)
	}
}

func TestResetPassword_KeepsTheLinkWhenItFails(t *testing.T) {
	t.Parallel()
	pool, rdb := testkit.Postgres(t), testkit.Redis(t)
	id := registerUser(t, pool, "ana@example.com")
	token := newToken(t, pool, id, EmailReset)

	if err := New(pool, rdb).ResetPassword(t.Context(), token, "short"); !errors.Is(err, ErrPasswordLength) {
		t.Errorf("short password: error = %v, want ErrPasswordLength", err)
	}
	// Old sessions can't be ended without Redis, so nothing may change.
	if err := New(pool, testkit.BrokenRedis(t)).ResetPassword(t.Context(), token, newPassword); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Redis: error = %v, want ErrUnavailable", err)
	}
	if err := New(pool, rdb).ResetPassword(t.Context(), token, newPassword); err != nil {
		t.Errorf("the link stopped working after failed attempts: %v", err)
	}
}

func TestResetPassword_RefusesOtherLinks(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	id := registerUser(t, pool, "ana@example.com")
	verify := newToken(t, pool, id, EmailVerify)
	if err := New(pool, testkit.Redis(t)).ResetPassword(t.Context(), verify, newPassword); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("error = %v, want ErrInvalidToken", err)
	}
}

func TestRequestPasswordReset_AnswersTheSameForEveryone(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	registerUser(t, pool, "ana@example.com")
	for _, email := range []string{"Ana@example.com", "nobody@example.com"} {
		if err := New(pool, nil).RequestPasswordReset(t.Context(), email); err != nil {
			t.Errorf("%s: error = %v, want nil", email, err)
		}
	}
	if got := jobs(t, pool); len(got) != 2 || got[1] != EmailReset {
		t.Errorf("email jobs = %v, want [verify reset]", got)
	}
}
