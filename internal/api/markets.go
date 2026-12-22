package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

type marketBody struct {
	Symbol          string `json:"symbol"`
	PriceDecimals   int32  `json:"price_decimals"`
	QtyDecimals     int32  `json:"quantity_decimals"`
	MaxQuantity     string `json:"max_quantity"`
	MaxLeverage     int64  `json:"max_leverage"`
	DefaultLeverage int64  `json:"default_leverage"`
	Maintenance     string `json:"maintenance_rate"`
	MakerFee        string `json:"maker_fee"`
	TakerFee        string `json:"taker_fee"`
	tickerBody
}

// tickerBody holds the prices that change all the time.
type tickerBody struct {
	IndexPrice string `json:"index_price"`
	MarkPrice  string `json:"mark_price"`
	// LastPrice is null before the first trade.
	LastPrice *string `json:"last_price"`
	fundingEstimate
}

func newTickerBody(m *exchangev1.Market) tickerBody {
	return tickerBody{
		IndexPrice: priceText(m, m.GetIndexPrice()), MarkPrice: priceText(m, m.GetMarkPrice()), LastPrice: optionalPrice(m, m.GetLastPrice()),
		fundingEstimate: newFundingEstimate(m),
	}
}

// optionalPrice returns nil for a price that doesn't exist.
func optionalPrice(m *exchangev1.Market, ticks int64) *string {
	if ticks == 0 {
		return nil
	}
	text := priceText(m, ticks)
	return &text
}

// rateText writes parts per million as a fraction: 500 becomes 0.000500.
func rateText(ppm int64) string { return fixed.Format(ppm, 6) }

func (h tradingHandlers) markets(w http.ResponseWriter, r *http.Request) {
	all, err := h.trading.Markets(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := make([]marketBody, 0, len(all))
	for _, m := range all {
		body = append(body, marketBody{
			Symbol: m.GetSymbol(), PriceDecimals: m.GetPriceDecimals(), QtyDecimals: m.GetQtyDecimals(),
			MaxQuantity: qtyText(m, m.GetMaxQty()), MaxLeverage: m.GetMaxLeverage(), DefaultLeverage: m.GetDefaultLeverage(),
			Maintenance: rateText(m.GetMaintenance()), MakerFee: rateText(m.GetMakerFee()), TakerFee: rateText(m.GetTakerFee()),
			tickerBody: newTickerBody(m),
		})
	}
	writeJSON(w, http.StatusOK, body)
}

// bookBody holds pairs of price and quantity, best price first.
type bookBody struct {
	Bids [][2]string `json:"bids"`
	Asks [][2]string `json:"asks"`
}

func (h tradingHandlers) book(w http.ResponseWriter, r *http.Request) {
	book, m, err := h.trading.Book(r.Context(), chi.URLParam(r, "symbol"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newBookBody(m, book))
}

func newBookBody(m *exchangev1.Market, book *exchangev1.GetBookResponse) bookBody {
	return bookBody{bookLevels(m, book.GetBids()), bookLevels(m, book.GetAsks())}
}

func bookLevels(m *exchangev1.Market, levels []*exchangev1.BookLevel) [][2]string {
	out := make([][2]string, 0, len(levels))
	for _, l := range levels {
		out = append(out, [2]string{priceText(m, l.GetPrice()), qtyText(m, l.GetQty())})
	}
	return out
}
