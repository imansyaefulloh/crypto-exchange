package identity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"crypto-exchange/gen/db"
)

// SessionLifetime is how long a login lasts.
const SessionLifetime = 7 * 24 * time.Hour

var (
	// ErrNoSession means the user isn't logged in, or not any more.
	ErrNoSession = errors.New("no such session")
	// ErrUnavailable means Redis can't be reached, so nobody can be checked.
	ErrUnavailable = errors.New("sessions are unavailable")
)

// User is the person making a request.
type User struct {
	ID       uuid.UUID
	Email    string
	Verified bool
	Admin    bool
}

// Two kinds of Redis key: one session, and the set of a user's sessions. The
// set makes it possible to end them all.
func sessionKey(token string) string { return "session:" + hex.EncodeToString(hashToken(token)) }
func userSessionsKey(id uuid.UUID) string {
	return "user-sessions:" + id.String()
}

func (s *Service) startSession(ctx context.Context, userID uuid.UUID) (string, error) {
	token := rand.Text()
	key, all := sessionKey(token), userSessionsKey(userID)
	// A pipeline sends all commands at once, and TxPipelined runs them as one.
	_, err := s.redis.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, key, userID.String(), SessionLifetime)
		p.SAdd(ctx, all, key)
		p.Expire(ctx, all, SessionLifetime)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return token, nil
}

// UserBySession returns the user who owns a session token.
func (s *Service) UserBySession(ctx context.Context, token string) (User, error) {
	value, err := s.redis.Get(ctx, sessionKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return User{}, ErrNoSession
	} else if err != nil {
		return User{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return User{}, fmt.Errorf("session value: %w", err)
	}
	// Reading the user each time means a change, such as verifying the email,
	// works at once without logging in again.
	u, err := db.New(s.db).GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	} else if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	return User{ID: u.ID, Email: u.Email, Verified: u.VerifiedAt != nil, Admin: u.IsAdmin}, nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, token string) error {
	key := sessionKey(token)
	value, err := s.redis.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil
	} else if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	// The session has ended. Tidying up the set is only housekeeping.
	if id, err := uuid.Parse(value); err == nil {
		s.redis.SRem(ctx, userSessionsKey(id), key)
	}
	return nil
}

func (s *Service) endAllSessions(ctx context.Context, userID uuid.UUID) error {
	all := userSessionsKey(userID)
	keys, err := s.redis.SMembers(ctx, all).Result()
	if err == nil {
		err = s.redis.Del(ctx, append(keys, all)...).Err()
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}
