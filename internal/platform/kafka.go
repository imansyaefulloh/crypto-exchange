package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"
)

// Topics names the two logs that connect the services.
type Topics struct {
	Commands string // what users and the system ask for
	Events   string // what the engine decided
}

// NewTopics returns the names of the topics. Tests use a prefix to keep their
// messages apart; it is empty otherwise.
func NewTopics(prefix string) Topics {
	return Topics{Commands: prefix + "exchange.commands", Events: prefix + "exchange.events"}
}

// NewKafka returns a client for a comma-separated list of brokers. The caller
// must close it.
//
// By default the client waits until the broker has stored each message, and
// numbers messages so that a network retry can't store one twice.
func NewKafka(brokers string, opts ...kgo.Opt) (*kgo.Client, error) {
	client, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(strings.Split(brokers, ",")...),
		// Send at once. Waiting for more messages would delay every order.
		kgo.ProducerLinger(0),
	}, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	return client, nil
}

// EnsureTopics creates the topics that don't exist yet.
func EnsureTopics(ctx context.Context, client *kgo.Client, topics Topics) error {
	// Kafka keeps the order of messages only within one partition. Every
	// command can touch the same balance, so there must be just one.
	const partitions, replicas = 1, 1
	config := map[string]*string{
		// The broker's clock is the only one the engine trusts.
		"message.timestamp.type": new("LogAppendTime"),
		"retention.ms":           new("172800000"),  // 48 hours
		"retention.bytes":        new("2147483648"), // 2 GB
		"segment.bytes":          new("134217728"),  // Old data is deleted in steps of 128 MB.
	}
	results, err := kadm.NewClient(client).CreateTopics(ctx, partitions, replicas, config, topics.Commands, topics.Events)
	if err != nil {
		return fmt.Errorf("create topics: %w", err)
	}
	for _, r := range results {
		if r.Err != nil && !errors.Is(r.Err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("create topic %s: %w", r.Topic, r.Err)
		}
	}
	return nil
}

// Publish stores one message and waits until Kafka has confirmed it. The
// current trace travels along in the headers.
func Publish(ctx context.Context, client *kgo.Client, topic string, msg proto.Message) error {
	var stored kgo.FirstErrPromise
	if err := Produce(ctx, client, topic, msg, stored.Promise()); err != nil {
		return err
	}
	if err := stored.Err(); err != nil {
		return fmt.Errorf("publish to %s: %w", topic, err)
	}
	return nil
}

// Produce is Publish without the waiting. It calls done when Kafka has answered.
func Produce(ctx context.Context, client *kgo.Client, topic string, msg proto.Message, done func(*kgo.Record, error)) error {
	// The new span goes where the current one goes. Without a current span,
	// this does nothing.
	tracer := trace.SpanFromContext(ctx).TracerProvider().Tracer(tracerName)
	ctx, span := tracer.Start(ctx, "publish", trace.WithSpanKind(trace.SpanKindProducer))
	record, err := NewRecord(ctx, topic, msg)
	if err != nil {
		span.End()
		done(record, err)
		return err
	}
	client.Produce(ctx, record, func(r *kgo.Record, err error) {
		EndSpan(span, err)
		done(r, err)
	})
	return nil
}

// NewRecord prepares a message for sending.
func NewRecord(ctx context.Context, topic string, msg proto.Message) (*kgo.Record, error) {
	value, err := proto.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("encode message: %w", err)
	}
	record := &kgo.Record{Topic: topic, Value: value}
	otel.GetTextMapPropagator().Inject(ctx, headers{record})
	return record, nil
}

// RecordContext returns ctx with the trace of the sender.
func RecordContext(ctx context.Context, record *kgo.Record) context.Context {
	return otel.GetTextMapPropagator().Extract(ctx, headers{record})
}

// headers lets OpenTelemetry read and write Kafka headers.
type headers struct{ record *kgo.Record }

func (h headers) Get(key string) string {
	for _, header := range h.record.Headers {
		if header.Key == key {
			return string(header.Value)
		}
	}
	return ""
}

func (h headers) Set(key, value string) {
	h.record.Headers = append(h.record.Headers, kgo.RecordHeader{Key: key, Value: []byte(value)})
}

func (h headers) Keys() []string {
	keys := make([]string, 0, len(h.record.Headers))
	for _, header := range h.record.Headers {
		keys = append(keys, header.Key)
	}
	return keys
}
