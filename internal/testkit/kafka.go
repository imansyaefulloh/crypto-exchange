//go:build integration

package testkit

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"crypto-exchange/internal/platform"
)

// KafkaImage must stay the same as the image in deploy/compose.yml.
const KafkaImage = "apache/kafka:4.4.0"

var sharedKafka = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// Kafka tells clients which address to use, so it has to know its public
	// port before it starts.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		return "", err
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	_, err = testcontainers.Run(ctx, KafkaImage,
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithEnv(map[string]string{
			"KAFKA_NODE_ID":                                  "1",
			"KAFKA_PROCESS_ROLES":                            "broker,controller",
			"KAFKA_CONTROLLER_QUORUM_VOTERS":                 "1@localhost:9093",
			"KAFKA_CONTROLLER_LISTENER_NAMES":                "CONTROLLER",
			"KAFKA_LISTENERS":                                "PLAINTEXT://:9092,CONTROLLER://:9093",
			"KAFKA_ADVERTISED_LISTENERS":                     "PLAINTEXT://" + addr,
			"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP":           "PLAINTEXT:PLAINTEXT,CONTROLLER:PLAINTEXT",
			"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR":         "1",
			"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR": "1",
			"KAFKA_HEAP_OPTS":                                "-Xms256m -Xmx256m",
		}),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.PortBindings = network.PortMap{
				network.MustParsePort("9092/tcp"): {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: fmt.Sprint(port)}},
			}
		}),
		testcontainers.WithWaitStrategy(wait.ForLog("Kafka Server started").WithStartupTimeout(90*time.Second)),
	)
	if err != nil {
		return "", fmt.Errorf("start kafka: %w", err)
	}
	return addr, nil
})

var topicCount atomic.Int64

// Kafka returns the address of a real broker and topics that belong only to
// this test.
func Kafka(t *testing.T) (broker string, topics platform.Topics) {
	t.Helper()
	broker, err := sharedKafka()
	if err != nil {
		t.Fatal(err)
	}
	n := topicCount.Add(1)
	topics = platform.Topics{Commands: fmt.Sprintf("commands-%d", n), Events: fmt.Sprintf("events-%d", n)}
	client, err := platform.NewKafka(broker)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := platform.EnsureTopics(t.Context(), client, topics); err != nil {
		t.Fatal(err)
	}
	return broker, topics
}
