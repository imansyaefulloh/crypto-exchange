package worker

import (
	"testing"
	"time"
)

func TestRetryDelay_GrowsUpToALimit(t *testing.T) {
	t.Parallel()
	for attempts, want := range map[int32]time.Duration{
		0: 5 * time.Second, 1: 10 * time.Second, 3: 40 * time.Second,
		10: time.Hour, 100: time.Hour,
	} {
		if got := retryDelay(attempts); got != want {
			t.Errorf("retryDelay(%d) = %v, want %v", attempts, got, want)
		}
	}
}
