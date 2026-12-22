package simulator

import (
	"math"
	"slices"
	"testing"

	"crypto-exchange/internal/fixed"
)

const start fixed.Price = 600_000

var normal = effect{volatility: 1}

func steps(p *Price, n int) []fixed.Price {
	prices := make([]fixed.Price, n)
	for i := range prices {
		prices[i] = p.Next(normal)
	}
	return prices
}

func TestPrice_TheSeedDecidesEverything(t *testing.T) {
	t.Parallel()
	first := steps(NewPrice(start, start, 7, "BTC"), 1000)
	if !slices.Equal(first, steps(NewPrice(start, start, 7, "BTC"), 1000)) {
		t.Error("the same seed gave other prices")
	}
	if slices.Equal(first, steps(NewPrice(start, start, 8, "BTC"), 1000)) {
		t.Error("another seed gave the same prices")
	}
	if slices.Equal(first, steps(NewPrice(start, start, 7, "ETH"), 1000)) {
		t.Error("both markets move together")
	}
}

func TestPrice_ContinuesFromTheCurrentPrice(t *testing.T) {
	t.Parallel()
	next := NewPrice(start, 650_000, 1, "BTC").Next(normal)
	if next < 648_000 || next > 652_000 {
		t.Errorf("the price jumped from 650000 to %d", next)
	}
}

// Thirty simulated days, twice per second.
func TestPrice_StaysReasonableForAMonth(t *testing.T) {
	t.Parallel()
	const day = 2 * 24 * 60 * 60
	for seed := range uint64(2) {
		p := NewPrice(start, start, seed, "BTC")
		var sum, biggestStep float64
		low, high, last := start, start, start
		for range 30 * day {
			price := p.Next(normal)
			low, high = min(low, price), max(high, price)
			biggestStep = max(biggestStep, math.Abs(float64(price-last))/float64(last))
			sum += float64(price)
			last = price
		}
		mean := sum / (30 * day)
		if low < start*7/10 || high > start*14/10 {
			t.Errorf("seed %d: prices went from %d to %d", seed, low, high)
		}
		if math.Abs(mean-float64(start)) > 0.05*float64(start) {
			t.Errorf("seed %d: the average is %.0f, want about %d", seed, mean, start)
		}
		if float64(high-low) < 0.02*float64(start) {
			t.Errorf("seed %d: the price hardly moved: %d to %d", seed, low, high)
		}
		if biggestStep > 0.005 {
			t.Errorf("seed %d: one step was %.2f%%", seed, 100*biggestStep)
		}
	}
}

func TestPrice_ReturnsToTheStart(t *testing.T) {
	t.Parallel()
	var sum float64
	const runs = 20
	for seed := range uint64(runs) {
		p := NewPrice(start, start*13/10, seed, "BTC")
		all := steps(p, 2*4*24*60*60)
		sum += float64(all[len(all)-1])
	}
	if mean := sum / runs; mean > 1.03*float64(start) {
		t.Errorf("four days later, the price is still %.0f on average", mean)
	}
}

func TestPrice_NeverReachesZero(t *testing.T) {
	t.Parallel()
	for _, price := range steps(NewPrice(1, 1, 3, "TINY"), 100_000) {
		if price < 1 {
			t.Fatalf("got the price %d", price)
		}
	}
}
