package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
	"crypto-exchange/internal/trading"
)

type tradingService interface {
	Place(ctx context.Context, userID uuid.UUID, o trading.NewOrder, key string) (uuid.UUID, error)
	Cancel(ctx context.Context, userID, orderID uuid.UUID) error
	CancelAll(ctx context.Context, userID uuid.UUID, symbol string) error
	SetLeverage(ctx context.Context, userID uuid.UUID, symbol string, leverage int64) error
	Orders(ctx context.Context, userID uuid.UUID, f trading.OrderFilter) ([]db.Order, error)
	Fills(ctx context.Context, userID uuid.UUID, symbol string, before int64) ([]db.Fill, error)
	SetTriggers(ctx context.Context, userID uuid.UUID, symbol, takeProfit, stopLoss string) error
	Triggers(ctx context.Context, userID uuid.UUID, symbol string, before uuid.UUID) ([]db.Trigger, error)
	FundingRates(ctx context.Context, symbol string) (*exchangev1.Market, []db.FundingRate, error)
	FundingPayments(ctx context.Context, userID uuid.UUID, symbol string, before int64) ([]db.FundingPayment, error)
	Liquidations(ctx context.Context, userID uuid.UUID, symbol string, before uuid.UUID) ([]db.Liquidation, error)
	Markets(ctx context.Context) ([]*exchangev1.Market, error)
	Settings(ctx context.Context) (map[string]*exchangev1.Market, error)
	Book(ctx context.Context, symbol string) (*exchangev1.GetBookResponse, *exchangev1.Market, error)
}

type tradingHandlers struct {
	log     *slog.Logger
	trading tradingService
	limits  limits
}

func (h tradingHandlers) place(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Symbol     string `json:"symbol"`
		Side       string `json:"side"`
		Type       string `json:"type"`
		Price      string `json:"price"`
		Quantity   string `json:"quantity"`
		ReduceOnly bool   `json:"reduce_only"`
		TakeProfit string `json:"take_profit"`
		StopLoss   string `json:"stop_loss"`
	}
	user := currentUser(r.Context())
	if !h.limits.check(w, r, limitOrder, user.ID.String()) {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok || !readJSON(w, r, &body) {
		return
	}
	id, err := h.trading.Place(r.Context(), user.ID, trading.NewOrder{
		Symbol: body.Symbol, Side: body.Side, Type: body.Type, Price: body.Price, Qty: body.Quantity,
		ReduceOnly: body.ReduceOnly, TakeProfit: body.TakeProfit, StopLoss: body.StopLoss,
	}, key)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}{id.String(), "pending"})
}

func (h tradingHandlers) cancel(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	if !h.limits.check(w, r, limitCancel, user.ID.String()) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, http.StatusNotFound, "order_not_found", "There is no such order.")
		return
	}
	if err := h.trading.Cancel(r.Context(), user.ID, id); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"pending"})
}

func (h tradingHandlers) cancelAll(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	if !h.limits.check(w, r, limitCancel, user.ID.String()) {
		return
	}
	if err := h.trading.CancelAll(r.Context(), user.ID, r.URL.Query().Get("symbol")); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"pending"})
}

func (h tradingHandlers) setLeverage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Leverage int64 `json:"leverage"`
	}
	user := currentUser(r.Context())
	if !h.limits.check(w, r, limitOrder, user.ID.String()) || !readJSON(w, r, &body) {
		return
	}
	if err := h.trading.SetLeverage(r.Context(), user.ID, chi.URLParam(r, "symbol"), body.Leverage); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"pending"})
}

type orderBody struct {
	ID         string `json:"id"`
	Symbol     string `json:"symbol"`
	Side       string `json:"side"`
	Type       string `json:"type"`
	Price      string `json:"price"`
	Quantity   string `json:"quantity"`
	Filled     string `json:"filled"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	ReduceOnly bool   `json:"reduce_only"`
	// Both are null when the order has none.
	TakeProfit *string `json:"take_profit"`
	StopLoss   *string `json:"stop_loss"`
	// Version is higher for a newer state of the same order. The live stream
	// and the database can overtake each other.
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}

func (h tradingHandlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, ok := idCursor(w, r)
	if !ok {
		return
	}
	if state := q.Get("state"); state != "" && state != "open" {
		writeError(w, r, http.StatusBadRequest, "invalid_state", "The state can only be open.")
		return
	}
	orders, err := h.trading.Orders(r.Context(), currentUser(r.Context()).ID,
		trading.OrderFilter{Symbol: q.Get("symbol"), OpenOnly: q.Get("state") == "open", Before: before})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	markets, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := page[orderBody]{Items: make([]orderBody, 0, len(orders))}
	for _, o := range orders {
		// A rejected order can name a market that doesn't exist.
		p.Items = append(p.Items, newOrderBody(markets[o.Symbol], o))
	}
	if len(orders) == trading.PageSize {
		p.Next = &p.Items[len(p.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, p)
}

func newOrderBody(m *exchangev1.Market, o db.Order) orderBody {
	return orderBody{
		ID: o.ID.String(), Symbol: o.Symbol, Side: o.Side, Type: o.Type, Price: priceText(m, o.Price),
		Quantity: qtyText(m, o.Qty), Filled: qtyText(m, o.Filled), Status: o.Status, Reason: o.Reason, ReduceOnly: o.ReduceOnly,
		TakeProfit: optionalPrice(m, o.TakeProfit), StopLoss: optionalPrice(m, o.StopLoss),
		Version: o.CommandOffset, CreatedAt: o.CreatedAt,
	}
}

func priceText(m *exchangev1.Market, ticks int64) string {
	return fixed.Format(ticks, int(m.GetPriceDecimals()))
}
func qtyText(m *exchangev1.Market, lots int64) string {
	return fixed.Format(lots, int(m.GetQtyDecimals()))
}

// idCursor is pageCursor for rows that have a UUID.
func idCursor(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	text := r.URL.Query().Get("before")
	if text == "" {
		return uuid.Max(), true
	}
	before, err := uuid.Parse(text)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_cursor", "The value of before isn't valid.")
		return uuid.UUID{}, false
	}
	return before, true
}

func (h tradingHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, trading.ErrMarket):
		writeError(w, r, http.StatusNotFound, "unknown_market", "There is no such market.")
	case errors.Is(err, trading.ErrPrice):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_price", "The price must be a multiple of the market's price step.")
	case errors.Is(err, trading.ErrQuantity):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_quantity",
			"The quantity must be a multiple of the market's quantity step, and not above its maximum.")
	case errors.Is(err, trading.ErrOrder):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_order", "The side must be buy or sell, and the type limit or market.")
	case errors.Is(err, trading.ErrTrigger):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_trigger",
			"For a long position, the take-profit must be above the price and the stop-loss below it. For a short position, it is the other way round.")
	case errors.Is(err, trading.ErrNoPosition):
		writeError(w, r, http.StatusConflict, "no_position", "You have no open position in this market.")
	case errors.Is(err, trading.ErrClosing):
		writeError(w, r, http.StatusConflict, "position_closing", "This position is being closed right now.")
	case errors.Is(err, trading.ErrLeverage):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_leverage", "Choose a whole number from 1 to the market's maximum.")
	case errors.Is(err, trading.ErrLeverageInUse):
		writeError(w, r, http.StatusConflict, "leverage_in_use", "Close your position and cancel your orders in this market first.")
	case errors.Is(err, trading.ErrKeyReused):
		writeError(w, r, http.StatusUnprocessableEntity, "idempotency_key_reused", "This Idempotency-Key was used for another order.")
	case errors.Is(err, trading.ErrUnavailable):
		writeUnavailable(w, r, h.log, "trading", err)
	default:
		writeInternalError(w, r, h.log, err)
	}
}
