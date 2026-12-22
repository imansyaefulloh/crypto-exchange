// Package simulator invents the world around the exchange: index prices, and
// traders who are always there.
package simulator

import (
	"hash/fnv"
	"math"
	"math/rand/v2"
	"time"

	"crypto-exchange/internal/fixed"
)

// TickEvery is the time between two index prices.
const TickEvery = 500 * time.Millisecond

const (
	// yearlyVolatility is similar to that of Bitcoin: 60% per year.
	yearlyVolatility = 0.6
	// Half of a distance to the start is gone after this time.
	priceHalfLife = 12 * time.Hour
	// Markets have calm and wild phases. Volatility changes by a random factor
	// that is usually between 0.6 and 1.6.
	moodHalfLife = 10 * time.Minute
	moodSpread   = 0.5
)

// Price is a random walk that is slowly pulled back to its start.
//
// It calculates with logarithms, so the price can never become negative, and
// +10% is as likely as the way back. Floating-point numbers are fine here, as
// this is not money yet. Next returns whole ticks.
type Price struct {
	random *rand.Rand
	start  float64
	// distance is the logarithm of price/start.
	distance float64
	// mood is the logarithm of the current factor for the volatility.
	mood float64

	pricePull, moodPull, step float64
}

// NewPrice returns a walk around start that begins at current. The same seed
// and market always give the same walk.
func NewPrice(start, current fixed.Price, seed uint64, symbol string) *Price {
	h := fnv.New64a()
	_, _ = h.Write([]byte(symbol)) // A hash never fails.
	year := 365 * 24 * time.Hour
	return &Price{
		random:   rand.New(rand.NewPCG(seed, h.Sum64())), //nolint:gosec // a simulation needs no secret randomness
		start:    float64(start),
		distance: math.Log(float64(current) / float64(start)),
		step:     yearlyVolatility * math.Sqrt(float64(TickEvery)/float64(year)),
		// The part that is lost in one tick.
		pricePull: 1 - math.Pow(0.5, float64(TickEvery)/float64(priceHalfLife)),
		moodPull:  1 - math.Pow(0.5, float64(TickEvery)/float64(moodHalfLife)),
	}
}

// Next moves the price by one tick.
func (p *Price) Next() fixed.Price {
	p.mood = p.mood*(1-p.moodPull) + moodSpread*math.Sqrt(2*p.moodPull)*p.random.NormFloat64()
	p.distance = p.distance*(1-p.pricePull) + p.step*math.Exp(p.mood)*p.random.NormFloat64()
	return max(1, fixed.Price(math.Round(p.start*math.Exp(p.distance))))
}
