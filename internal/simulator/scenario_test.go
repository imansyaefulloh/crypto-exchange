package simulator

import (
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/fixed"
)

// play runs a price through a scenario, and some time before and after it.
func play(t *testing.T, name string) (before, end, later fixed.Price, biggestStep float64) {
	t.Helper()
	s, p := &Scenarios{}, NewPrice(start, start, 3, "BTC")
	last := start
	run := func(d time.Duration) fixed.Price {
		for range d / TickEvery {
			next := p.Next(s.tick())
			biggestStep = max(biggestStep, math.Abs(float64(next-last))/float64(last))
			last = next
		}
		return last
	}
	before = run(time.Minute)
	if err := s.Start(name); err != nil {
		t.Fatal(err)
	}
	end = run(scenarios[name].length)
	if running, _, _ := s.Status(); running != "" {
		t.Errorf("%s is still running after its end", name)
	}
	return before, end, run(time.Minute), biggestStep
}

func TestScenario_CrashAndPump(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]float64{"crash": 0.85, "pump": 1.15} {
		before, end, later, step := play(t, name)
		if got := float64(end) / float64(before); math.Abs(got-want) > 0.005 {
			t.Errorf("%s: the price changed by a factor of %.3f, want %.2f", name, got, want)
		}
		if math.Abs(float64(later)/float64(end)-1) > 0.01 {
			t.Errorf("%s: the price jumped from %d to %d afterwards", name, end, later)
		}
		if step > 0.005 {
			t.Errorf("%s: one step was %.2f%%, want a smooth move", name, 100*step)
		}
	}
	if scenarios["crash"].length != time.Minute || scenarios["pump"].length != time.Minute {
		t.Error("a crash and a pump take 60 seconds")
	}
}

func TestScenario_CalmMovesLess(t *testing.T) {
	t.Parallel()
	moves := func(calm bool) (sum float64) {
		s, p := &Scenarios{}, NewPrice(start, start, 3, "BTC")
		if calm {
			if err := s.Start("calm"); err != nil {
				t.Fatal(err)
			}
		}
		last := start
		for range 500 {
			next := p.Next(s.tick())
			sum += math.Abs(float64(next - last))
			last = next
		}
		return sum
	}
	if calm, normal := moves(true), moves(false); calm > normal/3 || calm == 0 {
		t.Errorf("calm prices moved by %.0f ticks, normal ones by %.0f", calm, normal)
	}
}

func TestScenario_OnlyOneAtATime(t *testing.T) {
	t.Parallel()
	s := &Scenarios{}
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for i := range 20 {
		wg.Go(func() { results <- s.Start([]string{"crash", "pump"}[i%2]) })
	}
	wg.Wait()
	close(results)
	started := 0
	for err := range results {
		if err == nil {
			started++
		} else if !errors.Is(err, ErrRunning) {
			t.Error(err)
		}
	}
	if started != 1 {
		t.Errorf("%d scenarios started, want 1", started)
	}
	for range 60 {
		s.tick()
	}
	if _, elapsed, total := s.Status(); elapsed != 30*time.Second || total != time.Minute {
		t.Errorf("after 30 seconds: %s of %s", elapsed, total)
	}
}

func TestControl_Answers(t *testing.T) {
	t.Parallel()
	c := Control{Scenarios: &Scenarios{}, Bots: &Counter{}}
	c.Bots.add("maker")
	begin := func(name string) codes.Code {
		_, err := c.StartScenario(t.Context(), &exchangev1.StartScenarioRequest{Scenario: name})
		return status.Code(err)
	}
	for _, tt := range []struct {
		name string
		want codes.Code
	}{{"flood", codes.InvalidArgument}, {"", codes.InvalidArgument}, {"crash", codes.OK}, {"calm", codes.FailedPrecondition}} {
		if got := begin(tt.name); got != tt.want {
			t.Errorf("%q: got %v, want %v", tt.name, got, tt.want)
		}
	}
	got, err := c.GetStatus(t.Context(), &exchangev1.GetStatusRequest{})
	if err != nil || got.GetScenario() != "crash" || got.GetTotalSeconds() != 60 || got.GetBotRequests()["maker"] != 1 {
		t.Errorf("status = %v, %v", got, err)
	}
}

func TestScenario_StopsBeforeThePriceIsAbsurd(t *testing.T) {
	t.Parallel()
	// Everybody can start a pump. Without a limit, sixty of them in one hour
	// would multiply the price by 4,000.
	for name, back := range map[string]string{"pump": "crash", "crash": "pump"} {
		s, p := &Scenarios{}, NewPrice(start, start, 3, "BTC")
		price, runs := start, 0
		for ; runs < 60; runs++ {
			err := s.Start(name)
			if errors.Is(err, ErrTooFar) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			for running := true; running; running = s.name != "" {
				price = p.Next(s.tick())
				s.saw(p.distance, p.distance)
			}
		}
		if ratio := float64(price) / float64(start); runs < 2 || ratio > 2 || ratio < 0.5 {
			t.Errorf("%d times %s: the price is %.2f times the start", runs, name, ratio)
		}
		if err := s.Start(back); err != nil {
			t.Errorf("the way back with a %s: %v", back, err)
		}
	}
}

func TestScenario_TheFarthestMarketCounts(t *testing.T) {
	t.Parallel()
	s := &Scenarios{}
	s.saw(-1, 0.1)
	c := Control{Scenarios: s, Bots: &Counter{}}
	if _, err := c.StartScenario(t.Context(), &exchangev1.StartScenarioRequest{Scenario: "crash"}); status.Code(err) != codes.OutOfRange {
		t.Errorf("a crash when one market is very low: %v", err)
	}
	if err := s.Start("calm"); err != nil {
		t.Errorf("a calm phase changes no price, but got %v", err)
	}
}
