package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"crypto-exchange/gen/db"
)

// RequestPasswordReset queues a reset email. It returns nil for unknown
// addresses too, so that callers can't find out who has an account.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	q := db.New(s.db)
	user, err := q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	if err := q.CreateEmailJob(ctx, db.CreateEmailJobParams{UserID: user.ID, Kind: EmailReset}); err != nil {
		return fmt.Errorf("queue email: %w", err)
	}
	return nil
}

// ResetPassword sets a new password and ends every session, so that someone
// who knew the old password is locked out.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := db.New(tx)
		userID, err := useToken(ctx, q, token, EmailReset)
		if err != nil {
			return err
		}
		// Hashing is expensive, so it happens only for a valid link.
		hash, err := hashPassword(password)
		if err != nil {
			return err
		}
		if err := q.SetPassword(ctx, db.SetPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if err := q.VerifyUser(ctx, userID); err != nil {
			return fmt.Errorf("verify user: %w", err)
		}
		// This comes last but still inside the transaction. If Redis fails,
		// nothing changes and the user can try the same link again.
		return s.endAllSessions(ctx, userID)
	})
}
