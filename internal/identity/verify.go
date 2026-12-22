package identity

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"crypto-exchange/gen/db"
)

// ErrInvalidToken means a link is unknown, expired, replaced, or already used.
// Callers can't tell which, because the difference helps only an attacker.
var ErrInvalidToken = errors.New("link is not valid")

// VerifyEmail marks the owner of the token as verified.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := db.New(tx)
		userID, err := useToken(ctx, q, token, EmailVerify)
		if err != nil {
			return err
		}
		if err := q.VerifyUser(ctx, userID); err != nil {
			return fmt.Errorf("verify user: %w", err)
		}
		return nil
	})
}

// ResendVerification queues a new link if the address belongs to an unverified
// user. It returns nil in every other case too, so that callers can't find out
// who has an account.
func (s *Service) ResendVerification(ctx context.Context, email string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	q := db.New(s.db)
	user, err := q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && user.VerifiedAt != nil) {
		return nil
	} else if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	if err := q.CreateEmailJob(ctx, db.CreateEmailJobParams{UserID: user.ID, Kind: EmailVerify}); err != nil {
		return fmt.Errorf("queue email: %w", err)
	}
	return nil
}

func useToken(ctx context.Context, q *db.Queries, token, kind string) (uuid.UUID, error) {
	userID, err := q.UseEmailToken(ctx, db.UseEmailTokenParams{TokenHash: hashToken(token), Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, ErrInvalidToken
	} else if err != nil {
		return uuid.UUID{}, fmt.Errorf("use token: %w", err)
	}
	return userID, nil
}
