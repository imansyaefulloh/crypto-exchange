//go:build integration

package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"crypto-exchange/internal/testkit"
)

func TestAllow_NeverExceedsTheBurstInParallel(t *testing.T) {
	t.Parallel()
	l := New(testkit.Redis(t), 1)
	rule := Rule{Name: "test", Burst: 10, Refill: time.Hour}

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			ok, _, err := l.Allow(t.Context(), rule, "ana")
			if err != nil {
				t.Error(err)
			}
			if ok {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()

	if n := allowed.Load(); n != 10 {
		t.Errorf("%d requests allowed, want 10", n)
	}
}

func TestAllow_RefillsAndSaysHowLongToWait(t *testing.T) {
	t.Parallel()
	l := New(testkit.Redis(t), 1)
	rule := Rule{Name: "test", Burst: 2, Refill: 200 * time.Millisecond}
	allow := func() (bool, time.Duration) {
		ok, wait, err := l.Allow(t.Context(), rule, "ana")
		if err != nil {
			t.Fatal(err)
		}
		return ok, wait
	}
	allow()
	allow()

	ok, wait := allow()
	if ok || wait <= 0 || wait > rule.Refill {
		t.Fatalf("empty bucket: allowed %v, wait %v", ok, wait)
	}
	time.Sleep(wait)
	if ok, _ := allow(); !ok {
		t.Error("refused after waiting as long as it said")
	}

	// However long nobody asks, the bucket holds no more than the burst.
	time.Sleep(5 * rule.Refill)
	allow()
	allow()
	if ok, _ := allow(); ok {
		t.Error("a full bucket held more than its burst")
	}
}

func TestAllow_KeepsPeopleAndRulesApart(t *testing.T) {
	t.Parallel()
	rdb := testkit.Redis(t)
	l := New(rdb, 1)
	a, b := Rule{"a", 1, time.Hour}, Rule{"b", 1, time.Hour}
	for _, c := range []struct {
		rule Rule
		key  string
		want bool
	}{{a, "ana", true}, {a, "ana", false}, {a, "ben", true}, {b, "ana", true}} {
		if ok, _, err := l.Allow(t.Context(), c.rule, c.key); err != nil || ok != c.want {
			t.Errorf("%s/%s: got %v, %v; want %v", c.rule.Name, c.key, ok, err, c.want)
		}
	}
	for _, key := range rdb.Keys(t.Context(), "*").Val() {
		if ttl := rdb.TTL(t.Context(), key).Val(); ttl <= 0 {
			t.Errorf("%s never expires", key)
		}
	}
}

func TestAllow_ReportsRedisFailure(t *testing.T) {
	t.Parallel()
	l := New(testkit.BrokenRedis(t), 1)
	if ok, _, err := l.Allow(t.Context(), Rule{"a", 1, time.Hour}, "ana"); err == nil || ok {
		t.Errorf("got %v, %v; want an error", ok, err)
	}
}
