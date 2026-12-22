package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5"

	"crypto-exchange/gen/db"
)

// ErrBadLogin covers every wrong email or password. Saying which one was wrong
// would tell an attacker who has an account.
var ErrBadLogin = errors.New("wrong email or password")

// pretendHash belongs to no user. See Login.
var pretendHash = sync.OnceValues(func() (string, error) { return hashPassword("nobody uses this password") })

// Login checks a password and starts a session. The returned token belongs in
// a cookie and nowhere else.
func (s *Service) Login(ctx context.Context, email, password string) (token string, err error) {
	hash, err := pretendHash()
	if err != nil {
		return "", err
	}
	var user db.User
	email, emailErr := normalizeEmail(email)
	if emailErr == nil {
		user, err = db.New(s.db).GetUserByEmail(ctx, email)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("find user: %w", err)
		}
	}
	found := emailErr == nil && err == nil
	if found {
		hash = user.PasswordHash
	}

	// This runs even when there is no such user. Otherwise a quick answer
	// would reveal that the email isn't registered.
	ok, err := checkPassword(password, hash)
	if err != nil {
		return "", err
	}
	if !ok || !found {
		return "", ErrBadLogin
	}
	return s.startSession(ctx, user.ID)
}
