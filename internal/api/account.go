package api

import (
	"math"
	"net/http"
	"strconv"
	"time"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/accounts"
	"crypto-exchange/internal/fixed"
)

func (h accountHandlers) balance(w http.ResponseWriter, r *http.Request) {
	b, err := h.accounts.Balance(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newAccountBody(b, markets))
}

type accountBody struct {
	Available   string         `json:"available"`
	InOrders    string         `json:"in_orders"`
	InPositions string         `json:"in_positions"`
	Positions   []positionBody `json:"positions"`
	// Leverage by market, only where the user has used it.
	Leverage map[string]int64 `json:"leverage"`
}

func newAccountBody(b accounts.Balance, markets map[string]*exchangev1.Market) accountBody {
	body := accountBody{
		Available: b.Available.String(), InOrders: b.InOrders.String(),
		Positions: make([]positionBody, 0, len(b.Positions)), Leverage: map[string]int64{},
	}
	for _, m := range b.Markets {
		body.Leverage[m.GetSymbol()] = m.GetLeverage()
	}
	var margins fixed.USDT
	for _, p := range b.Positions {
		margins += fixed.USDT(p.GetMargin())
		body.Positions = append(body.Positions, newPositionBody(markets[p.GetSymbol()], p))
	}
	body.InPositions = margins.String()
	return body
}

type positionBody struct {
	Symbol     string `json:"symbol"`
	Side       string `json:"side"`
	Quantity   string `json:"quantity"`
	EntryPrice string `json:"entry_price"`
	MarkPrice  string `json:"mark_price"`
	Margin     string `json:"margin"`
	Unrealized string `json:"unrealized_pnl"`
	// Liquidation is null when the position can't be liquidated.
	Liquidation *string `json:"liquidation_price"`
	Leverage    int64   `json:"leverage"`
	// Both are null when they aren't set.
	TakeProfit *string `json:"take_profit"`
	StopLoss   *string `json:"stop_loss"`
	// Closing means that a trigger or a liquidation is closing the position.
	Closing bool `json:"closing"`
}

func newPositionBody(m *exchangev1.Market, p *exchangev1.Position) positionBody {
	side, size := "long", p.GetSize()
	if size < 0 {
		side, size = "short", -size
	}
	return positionBody{
		Symbol: p.GetSymbol(), Side: side, Quantity: qtyText(m, size), EntryPrice: priceText(m, p.GetEntryPrice()),
		MarkPrice: priceText(m, p.GetMarkPrice()), Margin: fixed.USDT(p.GetMargin()).String(),
		Unrealized: fixed.USDT(p.GetUnrealizedPnl()).String(), Leverage: p.GetLeverage(),
		Liquidation: optionalPrice(m, p.GetLiquidationPrice()),
		TakeProfit:  optionalPrice(m, p.GetTakeProfit()), StopLoss: optionalPrice(m, p.GetStopLoss()), Closing: p.GetClosing(),
	}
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
