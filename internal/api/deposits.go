package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"crypto-exchange/gen/db"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/trading"
)

type accountsService interface {
	Deposit(ctx context.Context, userID uuid.UUID, amount fixed.USDT, key string) (db.Deposit, error)
	Deposits(ctx context.Context, userID, before uuid.UUID) ([]db.Deposit, error)
	Balance(ctx context.Context, userID uuid.UUID) (accounts.Balance, error)
	Ledger(ctx context.Context, userID uuid.UUID, before int64) ([]db.ListLedgerEntriesRow, error)
}

type accountHandlers struct {
	log      *slog.Logger
	accounts accountsService
	trading  tradingService
}

type depositBody struct {
	ID        string    `json:"id"`
	Amount    string    `json:"amount"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func newDepositBody(d db.Deposit) depositBody {
	return depositBody{d.ID.String(), fixed.USDT(d.Amount).String(), d.Status, d.CreatedAt}
}

func (h accountHandlers) deposit(w http.ResponseWriter, r *http.Request) {
	// Money is a string in JSON, because many languages read JSON numbers as
	// floats.
	var body struct {
		Amount string `json:"amount"`
	}
	key, ok := idempotencyKey(w, r)
	if !ok || !readJSON(w, r, &body) {
		return
	}
	amount, err := fixed.Parse(body.Amount, fixed.USDTDecimals)
	if err != nil {
		h.fail(w, r, accounts.ErrDepositAmount)
		return
	}
	d, err := h.accounts.Deposit(r.Context(), currentUser(r.Context()).ID, fixed.USDT(amount), key)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, newDepositBody(d))
}

func (h accountHandlers) deposits(w http.ResponseWriter, r *http.Request) {
	before, ok := idCursor(w, r)
	if !ok {
		return
	}
	rows, err := h.accounts.Deposits(r.Context(), currentUser(r.Context()).ID, before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[depositBody]{Items: make([]depositBody, 0, len(rows))}
	for _, d := range rows {
		p.Items = append(p.Items, newDepositBody(d))
	}
	if len(rows) == accounts.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}

func (h accountHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, accounts.ErrDepositAmount):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_amount", "Enter an amount from 0.000001 to 10,000 USDT.")
	case errors.Is(err, accounts.ErrDailyLimit):
		writeError(w, r, http.StatusUnprocessableEntity, "daily_limit", "You can deposit up to 50,000 USDT per day.")
	case errors.Is(err, accounts.ErrKeyReused):
		writeError(w, r, http.StatusUnprocessableEntity, "idempotency_key_reused", "This Idempotency-Key was used for another request.")
	case errors.Is(err, accounts.ErrUnavailable), errors.Is(err, trading.ErrUnavailable):
		h.log.ErrorContext(r.Context(), "engine unavailable", "error", err)
		writeUnavailable(w, r)
	default:
		writeInternalError(w, r, h.log, err)
	}
}
