package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"crypto-exchange/gen/db"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/fixed"
)

type fakeAccounts struct{ err error }

func (f fakeAccounts) Deposit(_ context.Context, _ uuid.UUID, amount fixed.USDT, _ string) (db.Deposit, error) {
	return db.Deposit{Amount: int64(amount), Status: "pending"}, f.err
}

func withKey(token, key string) func(*http.Request) {
	return func(r *http.Request) {
		withSession(token)(r)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
	}
}

func TestDeposit_Responses(t *testing.T) {
	t.Parallel()
	const good = `{"amount":"100.50"}`
	tests := []struct {
		name, body, token, key string
		err                    error
		status                 int
		want                   string
	}{
		{"accepted", good, "good-token", "k", nil, 202, `"amount":"100.500000"`},
		{"logged out", good, "", "k", nil, 401, "not_logged_in"},
		{"not verified", good, "unverified", "k", nil, 403, "email_not_verified"},
		{"no key", good, "good-token", "", nil, 400, "idempotency_key_required"},
		{"huge key", good, "good-token", strings.Repeat("k", 101), nil, 400, "idempotency_key_required"},
		{"not a number", `{"amount":"abc"}`, "good-token", "k", nil, 422, "invalid_amount"},
		{"JSON number", `{"amount":100.5}`, "good-token", "k", nil, 400, "invalid_json"},
		{"too much", good, "good-token", "k", accounts.ErrDepositAmount, 422, "invalid_amount"},
		{"daily limit", good, "good-token", "k", accounts.ErrDailyLimit, 422, "daily_limit"},
		{"other values", good, "good-token", "k", accounts.ErrKeyReused, 422, "idempotency_key_reused"},
		{"engine down", good, "good-token", "k", accounts.ErrUnavailable, 503, "unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := testDeps()
			d.Accounts = fakeAccounts{err: tt.err}
			rec := sendTo(d, "POST", "/api/v1/deposits", tt.body, withKey(tt.token, tt.key))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d %s, want %d with %s", rec.Code, rec.Body, tt.status, tt.want)
			}
		})
	}
}
