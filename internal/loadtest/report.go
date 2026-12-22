package loadtest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// Report is the result of a load test.
type Report struct {
	Sent, Accepted, Retries int
	// Refused counts the other answers by their error code.
	Refused map[string]int
	// Responses and Results are the times from the planned start of an order to
	// the answer of the API, and to its result in the live stream.
	Responses, Results []time.Duration

	NoLiveResult int // accepted, but the live stream never showed the result
	Saved        int // accepted and in the history with a final status
	Lost         int // accepted, but not finished in the history
	Repeated     int // in the history without a reason
	WrongFills   int // the fills don't add up to what the order says
}

// Problems lists everything that must never happen. Slowness isn't one of them.
func (r *Report) Problems() []string {
	var problems []string
	if r.Accepted == 0 {
		problems = append(problems, "no order was accepted")
	}
	for _, p := range []struct {
		count int
		text  string
	}{{r.Lost, "orders were lost"}, {r.Repeated, "orders were repeated"}, {r.WrongFills, "orders have missing or repeated fills"}} {
		if p.count > 0 {
			problems = append(problems, fmt.Sprintf("%d %s", p.count, p.text))
		}
	}
	return problems
}

func (r *Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Orders:   %d sent, %d accepted, %d tries repeated\n", r.Sent, r.Accepted, r.Retries)
	for _, code := range slices.Sorted(maps.Keys(r.Refused)) {
		fmt.Fprintf(&b, "Refused:  %d %s\n", r.Refused[code], code)
	}
	fmt.Fprintf(&b, "History:  %d saved, %d lost, %d repeated, %d with wrong fills\n", r.Saved, r.Lost, r.Repeated, r.WrongFills)
	fmt.Fprintf(&b, "Live:     %d results, %d without a live result\n\n", len(r.Results), r.NoLiveResult)
	fmt.Fprintf(&b, "%-22s %9s %9s %9s %9s\n", "Milliseconds until", "median", "95%", "99%", "slowest")
	for _, row := range []struct {
		name  string
		times []time.Duration
	}{{"the API answers", r.Responses}, {"the result arrives", r.Results}} {
		fmt.Fprintf(&b, "%-22s", row.name)
		for _, percent := range []float64{50, 95, 99, 100} {
			fmt.Fprintf(&b, " %9.1f", percentile(row.times, percent).Seconds()*1000)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// percentile returns the time that the given percentage of all times doesn't
// exceed. An average would hide the few slow orders that users complain about.
func percentile(times []time.Duration, percent float64) time.Duration {
	if len(times) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(times))
	return sorted[max(0, int(math.Ceil(percent/100*float64(len(sorted))))-1)]
}
