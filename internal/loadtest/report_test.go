package loadtest

import (
	"strings"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	t.Parallel()
	var times []time.Duration
	for i := 100; i >= 1; i-- { // The largest first: the order must not matter.
		times = append(times, time.Duration(i)*time.Millisecond)
	}
	for _, tt := range []struct {
		percent float64
		want    time.Duration
	}{{50, 50 * time.Millisecond}, {99, 99 * time.Millisecond}, {99.5, 100 * time.Millisecond}, {100, 100 * time.Millisecond}} {
		if got := percentile(times, tt.percent); got != tt.want {
			t.Errorf("percentile(%v) = %v, want %v", tt.percent, got, tt.want)
		}
	}
	if got := percentile(nil, 99); got != 0 {
		t.Errorf("percentile of nothing = %v, want 0", got)
	}
}

func TestReport_NamesEveryProblem(t *testing.T) {
	t.Parallel()
	good := Report{Accepted: 10, Saved: 10}
	if p := good.Problems(); len(p) != 0 {
		t.Errorf("problems = %v, want none", p)
	}
	// A result that came late in the history is a delay, not a loss.
	late := Report{Accepted: 10, Saved: 10, NoLiveResult: 1}
	if p := late.Problems(); len(p) != 0 || !strings.Contains(late.String(), "1 without a live result") {
		t.Errorf("problems = %v, report:\n%s", p, &late)
	}
	for name, bad := range map[string]Report{
		"nothing accepted": {},
		"lost":             {Accepted: 10, Saved: 9, Lost: 1},
		"repeated":         {Accepted: 10, Saved: 10, Repeated: 1},
		"wrong fills":      {Accepted: 10, Saved: 10, WrongFills: 1},
	} {
		if len(bad.Problems()) != 1 {
			t.Errorf("%s: problems = %v, want one", name, bad.Problems())
		}
	}
}

func TestCheckTarget_AllowsOnlyThisComputer(t *testing.T) {
	t.Parallel()
	for url, ok := range map[string]bool{
		"http://localhost:8080": true, "http://127.0.0.1": true, "http://[::1]:80": true,
		"https://example.com": false, "http://localhost.example.com": false, "http://10.0.0.1": false, "http://127.0.0.1@example.com": false,
	} {
		if err := CheckTarget(url, false); (err == nil) != ok {
			t.Errorf("CheckTarget(%s) = %v, want allowed = %t", url, err, ok)
		}
		if err := CheckTarget(url, true); err != nil {
			t.Errorf("CheckTarget(%s) = %v although remote targets are allowed", url, err)
		}
	}
	for _, url := range []string{"", "localhost:8080", "ftp://localhost"} {
		if CheckTarget(url, true) == nil {
			t.Errorf("CheckTarget(%q) = nil, want an error", url)
		}
	}
}
