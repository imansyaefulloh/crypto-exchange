package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/trading"
)

// fundingEstimate is part of the ticker. Longs pay when the rate is positive.
type fundingEstimate struct {
	Rate string `json:"funding_rate"`
	// NextAt is null when no settlement is planned.
	NextAt *time.Time `json:"next_funding_at"`
}

func newFundingEstimate(m *exchangev1.Market) fundingEstimate {
	e := fundingEstimate{Rate: rateText(m.GetFundingRate())}
	if m.GetNextFundingMs() != 0 {
		at := time.UnixMilli(m.GetNextFundingMs()).UTC()
		e.NextAt = &at
	}
	return e
}

type pastFundingRate struct {
	Rate      string    `json:"rate"`
	MarkPrice string    `json:"mark_price"`
	SettledAt time.Time `json:"settled_at"`
}

// fundingRates returns the estimate for the next settlement and the last rates.
func (h tradingHandlers) fundingRates(w http.ResponseWriter, r *http.Request) {
	m, rates, err := h.trading.FundingRates(r.Context(), chi.URLParam(r, "symbol"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := struct {
		fundingEstimate
		Past []pastFundingRate `json:"past"`
	}{newFundingEstimate(m), make([]pastFundingRate, 0, len(rates))}
	for _, f := range rates {
		body.Past = append(body.Past, pastFundingRate{rateText(f.Rate), priceText(m, f.MarkPrice), f.SettledAt})
	}
	writeJSON(w, http.StatusOK, body)
}

type fundingBody struct {
	// ID is missing in live messages, which come before the database knows it.
	ID       string `json:"id,omitempty"`
	Symbol   string `json:"symbol"`
	Side     string `json:"side"`
	Quantity string `json:"quantity"`
	// Amount is negative when the user paid.
	Amount    string    `json:"amount"`
	Rate      string    `json:"rate"`
	MarkPrice string    `json:"mark_price"`
	CreatedAt time.Time `json:"created_at"`
}

func newFundingBody(m *exchangev1.Market, p db.FundingPayment) fundingBody {
	b := fundingBody{
		Symbol: p.Symbol, Side: "long", Quantity: qtyText(m, max(p.Size, -p.Size)), Amount: fixed.USDT(p.Amount).String(),
		Rate: rateText(p.Rate), MarkPrice: priceText(m, p.MarkPrice), CreatedAt: p.CreatedAt,
	}
	if p.Size < 0 {
		b.Side = "short"
	}
	if p.ID != 0 {
		b.ID = strconv.FormatInt(p.ID, 10)
	}
	return b
}

func (h tradingHandlers) funding(w http.ResponseWriter, r *http.Request) {
	before, ok := pageCursor(w, r)
	if !ok {
		return
	}
	rows, err := h.trading.FundingPayments(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("symbol"), before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[fundingBody]{Items: make([]fundingBody, 0, len(rows))}
	for _, f := range rows {
		p.Items = append(p.Items, newFundingBody(markets[f.Symbol], f))
	}
	if len(rows) == trading.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}
