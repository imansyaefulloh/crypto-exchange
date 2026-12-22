package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
)

// How long each kind of link works.
var tokenLifetime = map[string]time.Duration{
	EmailVerify: 24 * time.Hour,
	EmailReset:  30 * time.Minute,
}

// CreateToken saves a new single-use token for an email link and cancels the
// user's older ones of the same kind. It returns the token itself, which must
// go only into the email.
func CreateToken(ctx context.Context, q *db.Queries, userID uuid.UUID, kind string) (string, error) {
	if err := q.DeleteUnusedEmailTokens(ctx, db.DeleteUnusedEmailTokensParams{UserID: userID, Kind: kind}); err != nil {
		return "", fmt.Errorf("cancel old tokens: %w", err)
	}
	// rand.Text has at least 128 random bits, far too many to guess.
	token := rand.Text()
	err := q.CreateEmailToken(ctx, db.CreateEmailTokenParams{
		TokenHash: hashToken(token), UserID: userID, Kind: kind,
		ExpiresAt: time.Now().Add(tokenLifetime[kind]),
	})
	if err != nil {
		return "", fmt.Errorf("save token: %w", err)
	}
	return token, nil
}

// hashToken can use a fast hash, unlike a password hash, because tokens are
// random and can't be guessed from a list of common words.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
