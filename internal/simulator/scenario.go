package simulator

import (
	"errors"
	"math"
	"sync"
	"time"
)

var (
	// ErrRunning means that another scenario hasn't ended yet.
	ErrRunning = errors.New("a scenario is already running")
	// ErrTooFar means that the price is already far away in that direction.
	ErrTooFar = errors.New("the price is too far from its start")
	// ErrScenario means that there is no scenario with this name.
	ErrScenario = errors.New("unknown scenario")
)

// effect is what a scenario does to a price during one tick.
type effect struct {
	// push is added to the logarithm of the price.
	push float64
	// volatility multiplies the size of random moves.
	volatility float64
}

var scenarios = map[string]struct {
	length time.Duration
	// change is the factor between the price before and after.
	change, volatility float64
}{
	"crash": {time.Minute, 0.85, 1},
	"pump":  {time.Minute, 1.15, 1},
	"calm":  {5 * time.Minute, 1, 0.2},
}

// farthest is how far a price may be from its start, as a factor, when a
// scenario pushes it even further away. Anybody can start one after the other,
// and an hour of pumps would otherwise multiply the price by 4,000.
const farthest = 1.5

// Scenarios lets a user take over the market for a while. It counts ticks
// instead of looking at the clock, so a slow moment can't cut a crash short.
type Scenarios struct {
	mu      sync.Mutex
	name    string
	elapsed time.Duration
	// lowest and highest are the latest distances of all markets.
	lowest, highest float64
}

// Start begins a scenario, unless one is running or the price is already far
// away in that direction.
func (s *Scenarios) Start(name string) error {
	wanted, ok := scenarios[name]
	if !ok {
		return ErrScenario
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.name != "" {
		return ErrRunning
	}
	limit := math.Log(farthest)
	if (wanted.change > 1 && s.highest > limit) || (wanted.change < 1 && s.lowest < -limit) {
		return ErrTooFar
	}
	s.name, s.elapsed = name, 0
	return nil
}

// Status returns the running scenario, or "".
func (s *Scenarios) Status() (name string, elapsed, total time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.name, s.elapsed, scenarios[s.name].length
}

// tick returns the effect for the next tick of all prices.
func (s *Scenarios) tick() effect {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.name == "" {
		return effect{volatility: 1}
	}
	now := scenarios[s.name]
	if s.elapsed += TickEvery; s.elapsed >= now.length {
		s.name = ""
	}
	// Equal steps of the logarithm are equal percentages of the price.
	return effect{push: math.Log(now.change) * float64(TickEvery) / float64(now.length), volatility: now.volatility}
}

// saw remembers how far the lowest and the highest price are from their start,
// as logarithms.
func (s *Scenarios) saw(lowest, highest float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lowest, s.highest = lowest, highest
}
