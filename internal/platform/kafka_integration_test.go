//go:build integration

package platform_test

import (
	"context"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

func TestKafka_CarriesMessagesWithTheirTrace(t *testing.T) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	broker, topics := testkit.Kafka(t)
	client, err := platform.NewKafka(broker, kgo.ConsumeTopics(topics.Commands))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	span := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	sent := &exchangev1.Command{UserId: "ana", Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: "d1", Amount: 5},
	}}

	before := time.Now()
	if err := platform.Publish(trace.ContextWithSpanContext(ctx, span), client, topics.Commands, sent); err != nil {
		t.Fatal(err)
	}
	records := client.PollFetches(ctx).Records()

	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}
	var got exchangev1.Command
	if err := proto.Unmarshal(records[0].Value, &got); err != nil || !proto.Equal(&got, sent) {
		t.Errorf("got %v, %v; want %v", &got, err, sent)
	}
	if id := trace.SpanContextFromContext(platform.RecordContext(ctx, records[0])).TraceID(); id != span.TraceID() {
		t.Errorf("trace id = %s, want %s", id, span.TraceID())
	}
	if d := records[0].Timestamp.Sub(before).Abs(); d > 10*time.Second {
		t.Errorf("record time is %v away from now", d)
	}
}

func TestEnsureTopics_SetsThemUpOnce(t *testing.T) {
	broker, topics := testkit.Kafka(t) // This calls EnsureTopics for the first time.
	client, err := platform.NewKafka(broker)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := platform.EnsureTopics(t.Context(), client, topics); err != nil {
		t.Errorf("second call: %v", err)
	}

	admin := kadm.NewClient(client)
	details, err := admin.ListTopics(t.Context(), topics.Commands, topics.Events)
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range details {
		if len(d.Partitions) != 1 {
			t.Errorf("%s has %d partitions, want 1", name, len(d.Partitions))
		}
	}
	configs, err := admin.DescribeTopicConfigs(t.Context(), topics.Commands)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"message.timestamp.type": "LogAppendTime", "retention.ms": "172800000", "retention.bytes": "2147483648"}
	for _, c := range configs[0].Configs {
		if value, ok := want[c.Key]; ok && c.MaybeValue() != value {
			t.Errorf("%s = %s, want %s", c.Key, c.MaybeValue(), value)
		}
	}
}
