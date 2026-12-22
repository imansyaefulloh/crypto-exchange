package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/trading"
)

type triggerBody struct {
	ID        string    `json:"id"`
	Symbol    string    `json:"symbol"`
	Kind      string    `json:"kind"`
	Price     string    `json:"price"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newTriggerBody(m *exchangev1.Market, t db.Trigger) triggerBody {
	return triggerBody{
		ID: t.ID.String(), Symbol: t.Symbol, Kind: t.Kind, Price: priceText(m, t.Price), Status: t.Status, Reason: t.Reason,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func (h tradingHandlers) triggers(w http.ResponseWriter, r *http.Request) {
	before, ok := idCursor(w, r)
	if !ok {
		return
	}
	rows, err := h.trading.Triggers(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("symbol"), before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[triggerBody]{Items: make([]triggerBody, 0, len(rows))}
	for _, t := range rows {
		p.Items = append(p.Items, newTriggerBody(markets[t.Symbol], t))
	}
	if len(rows) == trading.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}

// setTriggers replaces both triggers. One that is missing is removed.
func (h tradingHandlers) setTriggers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TakeProfit string `json:"take_profit"`
		StopLoss   string `json:"stop_loss"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	h.changeTriggers(w, r, body.TakeProfit, body.StopLoss)
}

func (h tradingHandlers) removeTriggers(w http.ResponseWriter, r *http.Request) {
	h.changeTriggers(w, r, "", "")
}

func (h tradingHandlers) changeTriggers(w http.ResponseWriter, r *http.Request, takeProfit, stopLoss string) {
	user := currentUser(r.Context())
	if !h.limits.check(w, r, limitOrder, user.ID.String()) {
		return
	}
	if err := h.trading.SetTriggers(r.Context(), user.ID, chi.URLParam(r, "symbol"), takeProfit, stopLoss); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"pending"})
}
