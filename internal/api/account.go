package api

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/fixed"
)

func (h accountHandlers) balance(w http.ResponseWriter, r *http.Request) {
	b, err := h.accounts.Balance(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Available string `json:"available"`
		InOrders  string `json:"in_orders"`
	}{b.Available.String(), b.InOrders.String()})
}

func (h accountHandlers) ledger(w http.ResponseWriter, r *http.Request) {
	before, ok := pageCursor(w, r)
	if !ok {
		return
	}
	rows, err := h.accounts.Ledger(r.Context(), currentUser(r.Context()).ID, before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	type entry struct {
		ID        string    `json:"id"`
		Reason    string    `json:"reason"`
		Amount    string    `json:"amount"`
		CreatedAt time.Time `json:"created_at"`
	}
	p := page[entry]{Items: []entry{}}
	for _, row := range rows {
		p.Items = append(p.Items, entry{strconv.FormatInt(row.ID, 10), row.Reason, fixed.USDT(row.Amount).String(), row.CreatedAt})
	}
	if len(rows) == accounts.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}

// page is one part of a long list. Next is null on the last page.
type page[T any] struct {
	Items []T     `json:"items"`
	Next  *string `json:"next"`
}

// pageCursor reads ?before=, the id of the last item that the client has. When
// it returns false, it has already answered.
func pageCursor(w http.ResponseWriter, r *http.Request) (int64, bool) {
	text := r.URL.Query().Get("before")
	if text == "" {
		return math.MaxInt64, true
	}
	before, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_cursor", "The value of before isn't valid.")
		return 0, false
	}
	return before, true
}
