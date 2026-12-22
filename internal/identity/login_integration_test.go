//go:build integration

package identity

import (
	"errors"
	"strings"
	"testing"
	"time"

	"crypto-exchange/internal/testkit"
)

func TestLogin_StartsASessionThatLogoutEnds(t *testing.T) {
	t.Parallel()
	pool, rdb := testkit.Postgres(t), testkit.Redis(t)
	id := registerUser(t, pool, "ana@example.com")
	s := New(pool, rdb)

	token, err := s.Login(t.Context(), " Ana@Example.com ", password)
	if err != nil {
		t.Fatal(err)
	}

	user, err := s.UserBySession(t.Context(), token)
	if err != nil || user.ID != id || user.Email != "ana@example.com" || user.Verified {
		t.Errorf("user = %+v, %v; want unverified ana", user, err)
	}
	for _, key := range rdb.Keys(t.Context(), "*").Val() {
		if strings.Contains(key, token) {
			t.Error("Redis contains the session token itself")
		}
		if ttl := rdb.TTL(t.Context(), key).Val(); ttl <= 0 || ttl > 7*24*time.Hour {
			t.Errorf("%s lives for %v, want at most 7 days", key, ttl)
		}
	}

	if err := s.Logout(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), token); !errors.Is(err, ErrNoSession) {
		t.Errorf("after logout: error = %v, want ErrNoSession", err)
	}
}

func TestLogin_GivesOneErrorForEveryWrongGuess(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	registerUser(t, pool, "ana@example.com")
	s := New(pool, testkit.Redis(t))

	for _, login := range [][2]string{
		{"ana@example.com", "a wrong password"},
		{"nobody@example.com", password},
		{"not an email", password},
		{"ana@example.com", ""},
	} {
		if _, err := s.Login(t.Context(), login[0], login[1]); !errors.Is(err, ErrBadLogin) {
			t.Errorf("%v: error = %v, want ErrBadLogin", login, err)
		}
	}
}

// Without the pretend hash, a missing account would answer about a hundred
// times faster than a real one.
func TestLogin_TakesAsLongForUnknownEmails(t *testing.T) {
	pool := testkit.Postgres(t)
	registerUser(t, pool, "ana@example.com")
	s := New(pool, testkit.Redis(t))
	fastest := func(email string) time.Duration {
		best := time.Hour
		for range 5 {
			start := time.Now()
			_, _ = s.Login(t.Context(), email, "a wrong password")
			best = min(best, time.Since(start))
		}
		return best
	}

	known, unknown := fastest("ana@example.com"), fastest("nobody@example.com")

	if unknown < known/2 {
		t.Errorf("unknown email took %v, known email took %v", unknown, known)
	}
}

func TestEndAllSessions_LeavesOtherUsersAlone(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	ana := registerUser(t, pool, "ana@example.com")
	registerUser(t, pool, "ben@example.com")
	s := New(pool, testkit.Redis(t))
	login := func(email string) string {
		token, err := s.Login(t.Context(), email, password)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	phone, laptop, ben := login("ana@example.com"), login("ana@example.com"), login("ben@example.com")

	if err := s.endAllSessions(t.Context(), ana); err != nil {
		t.Fatal(err)
	}

	for _, token := range []string{phone, laptop} {
		if _, err := s.UserBySession(t.Context(), token); !errors.Is(err, ErrNoSession) {
			t.Errorf("error = %v, want ErrNoSession", err)
		}
	}
	if _, err := s.UserBySession(t.Context(), ben); err != nil {
		t.Errorf("another user's session ended: %v", err)
	}
}

func TestLogin_FailsWhenRedisIsDown(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	registerUser(t, pool, "ana@example.com")
	s := New(pool, testkit.BrokenRedis(t))

	if _, err := s.Login(t.Context(), "ana@example.com", password); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Login() error = %v, want ErrUnavailable", err)
	}
	if _, err := s.UserBySession(t.Context(), "x"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("UserBySession() error = %v, want ErrUnavailable", err)
	}
}
