package api

import (
	"net/http"
	"strconv"
	"time"

	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/trading"
)

type fillBody struct {
	ID          string    `json:"id"`
	OrderID     string    `json:"order_id"`
	Symbol      string    `json:"symbol"`
	Side        string    `json:"side"`
	Price       string    `json:"price"`
	Quantity    string    `json:"quantity"`
	Fee         string    `json:"fee"`
	RealizedPnL string    `json:"realized_pnl"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

func (h tradingHandlers) fills(w http.ResponseWriter, r *http.Request) {
	before, ok := pageCursor(w, r)
	if !ok {
		return
	}
	fills, err := h.trading.Fills(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("symbol"), before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[fillBody]{Items: make([]fillBody, 0, len(fills))}
	for _, f := range fills {
		m := markets[f.Symbol]
		p.Items = append(p.Items, fillBody{
			ID: strconv.FormatInt(f.ID, 10), OrderID: f.OrderID.String(), Symbol: f.Symbol, Side: f.Side,
			Price: priceText(m, f.Price), Quantity: qtyText(m, f.Qty), Fee: fixed.USDT(f.Fee).String(),
			RealizedPnL: fixed.USDT(f.RealizedPnl).String(), Role: f.Role, CreatedAt: f.CreatedAt,
		})
	}
	if len(fills) == trading.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}
