package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/candles"
	"crypto-exchange/internal/trading"
)

const defaultCandles = 500

type candleService interface {
	Start(ctx context.Context, symbols []string) (candles.Position, error)
	Add(symbol string, price, qty int64, bought bool, at time.Time) []candles.Candle
	Changed() []candles.Candle
	History(ctx context.Context, symbol string, interval candles.Interval, before time.Time, n int) ([]candles.Candle, error)
	CustomHistory(ctx context.Context, symbol string, custom candles.Custom, before time.Time, n int) ([]candles.Candle, error)
	Trades(ctx context.Context, symbol string) ([]db.Trade, error)
}

type candleHandlers struct {
	tradingHandlers
	service candleService
}

type candleBody struct {
	Time   time.Time `json:"time"` // when the candle starts
	Open   string    `json:"open"`
	High   string    `json:"high"`
	Low    string    `json:"low"`
	Close  string    `json:"close"`
	Volume string    `json:"volume"`
	Bought string    `json:"buy_volume"` // The taker was the buyer.
}

func newCandleBody(m *exchangev1.Market, c candles.Candle) candleBody {
	return candleBody{
		Time: c.Start, Open: priceText(m, c.Open), High: priceText(m, c.High), Low: priceText(m, c.Low), Close: priceText(m, c.Close),
		Volume: qtyText(m, c.Volume), Bought: qtyText(m, c.Bought),
	}
}

type tradeBody struct {
	ID       string    `json:"id"`
	Price    string    `json:"price"`
	Quantity string    `json:"quantity"`
	Side     string    `json:"side"` // of the taker, who decided to trade now
	Time     time.Time `json:"time"`
}

func newTradeBody(m *exchangev1.Market, t db.Trade) tradeBody {
	return tradeBody{
		ID: strconv.FormatInt(t.TradeID, 10), Price: priceText(m, t.Price), Quantity: qtyText(m, t.Qty), Side: t.TakerSide, Time: t.CreatedAt,
	}
}

// market returns the market from the path. If there is none, it answers the
// request and returns nil.
func (h candleHandlers) market(w http.ResponseWriter, r *http.Request) *exchangev1.Market {
	all, err := h.trading.Settings(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return nil
	}
	m := all[chi.URLParam(r, "symbol")]
	if m == nil {
		h.fail(w, r, trading.ErrMarket)
	}
	return m
}

func (h candleHandlers) candles(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	interval, isSaved := candles.ParseInterval(query.Get("interval"))
	custom, isCustom := candles.ParseCustom(query.Get("interval"))
	if !isSaved && !isCustom {
		writeError(w, r, http.StatusBadRequest, "invalid_interval", "The interval must be a number and a unit: up to 59m, 23h, 365d, 52w, or 12M for months.")
		return
	}
	limit, err := defaultCandles, error(nil)
	if text := query.Get("limit"); text != "" {
		limit, err = strconv.Atoi(text)
	}
	if err != nil || limit < 1 || limit > candles.MaxCandles {
		writeError(w, r, http.StatusBadRequest, "invalid_limit", "The limit must be a number from 1 to 1000.")
		return
	}
	var before time.Time
	if text := query.Get("before"); text != "" {
		if before, err = time.Parse(time.RFC3339, text); err != nil || before.Year() < 2000 {
			writeError(w, r, http.StatusBadRequest, "invalid_time", "The time must look like 2026-01-31T12:00:00Z.")
			return
		}
	}
	m := h.market(w, r)
	if m == nil {
		return
	}
	var found []candles.Candle
	if isSaved {
		found, err = h.service.History(r.Context(), m.GetSymbol(), interval, before, limit)
	} else {
		found, err = h.service.CustomHistory(r.Context(), m.GetSymbol(), custom, before, limit)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := make([]candleBody, 0, len(found))
	for _, c := range found {
		body = append(body, newCandleBody(m, c))
	}
	writeJSON(w, http.StatusOK, body)
}

func (h candleHandlers) trades(w http.ResponseWriter, r *http.Request) {
	m := h.market(w, r)
	if m == nil {
		return
	}
	found, err := h.service.Trades(r.Context(), m.GetSymbol())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := make([]tradeBody, 0, len(found))
	for _, t := range found {
		body = append(body, newTradeBody(m, t))
	}
	writeJSON(w, http.StatusOK, body)
}
