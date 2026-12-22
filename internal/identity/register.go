// Package identity manages users: registration, email checks, login, and
// passwords.
package identity

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"crypto-exchange/gen/db"
)

// ErrInvalidEmail means the text isn't a usable email address.
var ErrInvalidEmail = errors.New("email address is not valid")

// The kinds of email job. The database allows only these values.
const (
	EmailVerify            = "verify"
	EmailAlreadyRegistered = "already_registered"
	EmailReset             = "reset"
)

// Service holds what the identity functions need.
type Service struct {
	db    *pgxpool.Pool
	redis *redis.Client
}

// New returns the identity service.
func New(pool *pgxpool.Pool, rdb *redis.Client) *Service {
	return &Service{db: pool, redis: rdb}
}

// Register creates an unverified user and queues a verification email.
//
// It returns nil for an address that is already registered, so callers can't
// find out who has an account. The owner gets an email about it instead.
func (s *Service) Register(ctx context.Context, email, password string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	// Hash before looking at the database, so that both cases take equally
	// long. Otherwise the response time would reveal who has an account.
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}

	// BeginFunc commits when the function returns nil and undoes everything
	// when it returns an error.
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := db.New(tx)
		kind := EmailVerify
		id, err := q.CreateUser(ctx, db.CreateUserParams{Email: email, PasswordHash: hash})
		if errors.Is(err, pgx.ErrNoRows) {
			existing, err := q.GetUserByEmail(ctx, email)
			if err != nil {
				return err
			}
			id, kind = existing.ID, EmailAlreadyRegistered
		} else if err != nil {
			return err
		}
		return q.CreateEmailJob(ctx, db.CreateEmailJobParams{UserID: id, Kind: kind})
	})
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	return nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Ana <ana@example.com>", which we don't want.
	// Nobody can own an address that ends in .invalid. Our bots have such ones.
	if err != nil || addr.Address != email || len(email) > 254 || strings.HasSuffix(email, ".invalid") {
		return "", ErrInvalidEmail
	}
	return email, nil
}
