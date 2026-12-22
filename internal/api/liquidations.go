package api

import (
	"net/http"
	"time"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/trading"
)

type liquidationBody struct {
	ID         string `json:"id"`
	Symbol     string `json:"symbol"`
	Side       string `json:"side"`
	Quantity   string `json:"quantity"`
	EntryPrice string `json:"entry_price"`
	Margin     string `json:"margin"`
	// MarkPrice is the price that caused it.
	MarkPrice string `json:"mark_price"`
	Closed    string `json:"closed"`
	// ClosePrice is the average, and null while nothing has been closed.
	ClosePrice  *string   `json:"close_price"`
	RealizedPnL string    `json:"realized_pnl"`
	Insured     string    `json:"insured"`
	Fee         string    `json:"fee"`
	Returned    string    `json:"returned"`
	Finished    bool      `json:"finished"`
	CreatedAt   time.Time `json:"created_at"`
}

func newLiquidationBody(m *exchangev1.Market, l db.Liquidation) liquidationBody {
	b := liquidationBody{
		ID: l.ID.String(), Symbol: l.Symbol, Side: "long", Quantity: qtyText(m, max(l.Size, -l.Size)),
		EntryPrice: priceText(m, averagePrice(l.EntryCost, max(l.Size, -l.Size))), Margin: fixed.USDT(l.Margin).String(),
		MarkPrice: priceText(m, l.MarkPrice), Closed: qtyText(m, l.ClosedQty), RealizedPnL: fixed.USDT(l.RealizedPnl).String(),
		Insured: fixed.USDT(l.Insured).String(), Fee: fixed.USDT(l.Fee).String(), Returned: fixed.USDT(l.Returned).String(),
		Finished: l.Finished, CreatedAt: l.CreatedAt,
	}
	if l.Size < 0 {
		b.Side = "short"
	}
	if l.ClosedQty > 0 {
		price := priceText(m, averagePrice(l.ClosedValue, l.ClosedQty))
		b.ClosePrice = &price
	}
	return b
}

// averagePrice returns the price at which qty lots have this value, rounded to
// a whole tick.
func averagePrice(value, qty int64) int64 {
	oneTick, err := fixed.Notional(1, fixed.Qty(qty))
	if err != nil || oneTick == 0 {
		return 0
	}
	return (value + int64(oneTick)/2) / int64(oneTick)
}

func (h tradingHandlers) liquidations(w http.ResponseWriter, r *http.Request) {
	before, ok := idCursor(w, r)
	if !ok {
		return
	}
	rows, err := h.trading.Liquidations(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("symbol"), before)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[liquidationBody]{Items: make([]liquidationBody, 0, len(rows))}
	for _, l := range rows {
		p.Items = append(p.Items, newLiquidationBody(markets[l.Symbol], l))
	}
	if len(rows) == trading.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}
