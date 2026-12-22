//go:build integration

package testkit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// RedisImage must stay the same as the image in deploy/compose.yml.
const RedisImage = "redis:8.8.6-alpine"

var sharedRedis = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c, err := testcontainers.Run(ctx, RedisImage,
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithCmd("redis-server", "--databases", "1000", "--save", ""),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")),
	)
	if err != nil {
		return "", err
	}
	return c.Endpoint(ctx, "")
})

var redisCount atomic.Int64

// Redis returns a client with an empty database of its own.
func Redis(t *testing.T) *redis.Client {
	t.Helper()
	addr, err := sharedRedis()
	if err != nil {
		t.Fatalf("start redis: %v", err)
	}
	client := redis.NewClient(&redis.Options{Addr: addr, DB: int(redisCount.Add(1))})
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// BrokenRedis returns a client whose server can't be reached.
func BrokenRedis(t *testing.T) *redis.Client {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	return client
}
