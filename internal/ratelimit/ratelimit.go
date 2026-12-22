// Package ratelimit limits how often someone can do something.
package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed bucket.lua
var bucketSource string

var bucket = redis.NewScript(bucketSource)

// Rule allows Burst requests at once, and one more after every Refill.
type Rule struct {
	Name   string
	Burst  int
	Refill time.Duration
}

// Limiter counts requests in Redis, so that limits also hold with several
// servers and after a restart.
type Limiter struct {
	redis *redis.Client
	scale int
}

// New returns a limiter. scale multiplies every burst and refill rate. It is 1
// on a real server; tests and local development use more.
func New(rdb *redis.Client, scale int) *Limiter {
	return &Limiter{redis: rdb, scale: max(scale, 1)}
}

// Allow takes one token from key's bucket. When it returns false, wait says
// how long it takes until the next token.
func (l *Limiter) Allow(ctx context.Context, rule Rule, key string) (ok bool, wait time.Duration, err error) {
	refillMillis := float64(rule.Refill.Microseconds()) / 1000 / float64(l.scale)
	ms, err := bucket.Run(ctx, l.redis, []string{"limit:" + rule.Name + ":" + key},
		rule.Burst*l.scale, refillMillis).Int64()
	if err != nil {
		return false, 0, fmt.Errorf("rate limit: %w", err)
	}
	return ms == 0, time.Duration(ms) * time.Millisecond, nil
}
