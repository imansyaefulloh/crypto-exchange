package engine

import (
	"fmt"
	"maps"
	"slices"

	"crypto-exchange/internal/fixed"
)

// Market holds the fixed settings of one market.
type Market struct {
	Symbol          string
	IndexPrice      fixed.Price // the price at the very beginning
	PriceDecimals   int32
	QtyDecimals     int32
	MaxQty          fixed.Qty // of one order
	MaxLeverage     int64
	DefaultLeverage int64
	Maintenance     fixed.PPM
	MakerFee        fixed.PPM
	TakerFee        fixed.PPM
	LiquidationFee  fixed.PPM
	// FundingEvery is the time between two settlements, in milliseconds. Zero
	// means that there are none.
	FundingEvery int64
}

// The same limits hold in every market.
const (
	priceBand     fixed.PPM = 10_000  // 1%: how far an order may cross the mark price
	farLimit      fixed.PPM = 500_000 // 50%: how far away an order may wait
	maxOpenOrders           = 100     // per user and market
)

// market is the changing part of a market.
type market struct {
	Index fixed.Price `json:"index"`
	Mark  fixed.Price `json:"mark"`
	// Basis is the average distance of the order book from the index, in
	// millionths of a tick.
	Basis int64 `json:"basis"`
	// Last is the price of the last trade, or 0.
	Last fixed.Price `json:"last"`
	// Trades is the number of trades so far.
	Trades int64 `json:"trades"`
	// These two give the average premium since the last settlement.
	PremiumSum   int64 `json:"premium_sum"`
	PremiumCount int64 `json:"premium_count"`
	// FundingAt is the time of the next settlement, in milliseconds since 1970.
	FundingAt int64 `json:"funding_at"`

	cfg  *Market
	bids bookSide
	asks bookSide
}

func newMarket(cfg *Market) *market {
	return &market{
		Index: cfg.IndexPrice, Mark: cfg.IndexPrice,
		cfg: cfg, bids: bookSide{side: Buy}, asks: bookSide{side: Sell},
	}
}

// own returns the side of the book where an order waits.
func (m *market) own(s Side) *bookSide {
	if s == Buy {
		return &m.bids
	}
	return &m.asks
}

// bandPrice is the worst price that an order may accept, if it may go this far
// beyond the mark price.
func (m *market) bandPrice(s Side, band fixed.PPM) fixed.Price {
	if s == Buy {
		return fixed.Price(mulFloor(int64(m.Mark), fixed.PPMScale+int64(band), fixed.PPMScale))
	}
	return fixed.Price(mulCeil(int64(m.Mark), fixed.PPMScale-int64(band), fixed.PPMScale))
}

// mulFloor and mulCeil are for numbers that were checked before: quantities,
// prices, and balances all have limits. An overflow would be a bug in the
// engine, and stopping is then better than continuing with a wrong number.
func mulFloor(a, b, c int64) int64 {
	v, err := fixed.MulDivFloor(a, b, c)
	if err != nil {
		panic(fmt.Sprintf("engine bug: %d * %d / %d: %v", a, b, c, err))
	}
	return v
}

func mulCeil(a, b, c int64) int64 {
	v, err := fixed.MulDivCeil(a, b, c)
	if err != nil {
		panic(fmt.Sprintf("engine bug: %d * %d / %d: %v", a, b, c, err))
	}
	return v
}

func notional(p fixed.Price, q fixed.Qty) fixed.USDT {
	v, err := fixed.Notional(p, q)
	if err != nil {
		panic(fmt.Sprintf("engine bug: notional of %d * %d: %v", p, q, err))
	}
	return v
}

func fee(value fixed.USDT, rate fixed.PPM) fixed.USDT {
	return fixed.USDT(mulCeil(int64(value), int64(rate), fixed.PPMScale))
}

// MarketView is a copy of a market, safe to keep.
type MarketView struct {
	Market
	Index, Mark, Last fixed.Price
	// FundingRate is the estimate for the settlement at NextFunding.
	FundingRate fixed.PPM
	NextFunding int64
}

// MarketViews returns all markets, sorted by symbol.
func (e *Engine) MarketViews() []MarketView {
	views := make([]MarketView, 0, len(e.Markets))
	for _, symbol := range slices.Sorted(maps.Keys(e.Markets)) {
		m := e.Markets[symbol]
		views = append(views, MarketView{Market: *m.cfg, Index: m.Index, Mark: m.Mark, Last: m.Last, FundingRate: m.fundingRate(), NextFunding: m.FundingAt})
	}
	return views
}

// Book returns the best prices of a market, or false when it doesn't exist.
func (e *Engine) Book(symbol string, depth int) (bids, asks []Level, ok bool) {
	m := e.Markets[symbol]
	if m == nil {
		return nil, nil, false
	}
	return m.bids.top(depth), m.asks.top(depth), true
}
