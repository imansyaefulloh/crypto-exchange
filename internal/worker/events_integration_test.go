//go:build integration

package worker

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/protobuf/proto"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

func newSaver(pool *pgxpool.Pool, broker string, topics platform.Topics) *EventSaver {
	return NewEventSaver(pool, broker, topics, slog.New(slog.DiscardHandler), noop.NewTracerProvider(), prometheus.NewRegistry())
}

// depositRow saves a pending deposit, like the API does.
func depositRow(t *testing.T, pool *pgxpool.Pool) (user, id uuid.UUID) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash)
		VALUES (gen_random_uuid() || '@example.com', 'x') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO deposits (user_id, idempotency_key, amount)
		VALUES ($1, 'k', 500) RETURNING id`, user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return user, id
}

// eventRecord wraps events the way they arrive from Kafka.
func eventRecord(t *testing.T, offset int64, events *exchangev1.Events) *kgo.Record {
	t.Helper()
	value, err := proto.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	return &kgo.Record{Offset: offset, Value: value}
}

func depositCommand(user, id uuid.UUID, amount int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: user.String(), Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: id.String(), Amount: amount},
	}}
}

type saved struct {
	status  string
	balance int64
}

func load(t *testing.T, pool *pgxpool.Pool, user, id uuid.UUID) saved {
	t.Helper()
	var s saved
	if err := pool.QueryRow(t.Context(), "SELECT status FROM deposits WHERE id = $1", id).Scan(&s.status); err != nil {
		t.Fatal(err)
	}
	balance, err := db.New(pool).LedgerBalance(t.Context(), "user:"+user.String()+":wallet")
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	s.balance = balance
	return s
}

func TestSave_ReadingARecordTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	user, id := depositRow(t, pool)
	s := newSaver(pool, "", platform.Topics{})
	events := engine.New(markets.Default()).Apply(depositCommand(user, id, 500), 0, 1000)

	// Kafka delivers the same record again, and the engine publishes the same
	// result again after a restart.
	for _, records := range [][]*kgo.Record{
		{eventRecord(t, 0, events)}, {eventRecord(t, 0, events)}, {eventRecord(t, 1, events), eventRecord(t, 2, events)},
	} {
		if err := s.save(t.Context(), records); err != nil {
			t.Fatal(err)
		}
		if got := load(t, pool, user, id); got != (saved{"completed", 500}) {
			t.Errorf("got %+v, want completed with 500", got)
		}
	}
}

func TestSave_AddsTheLastStepToATrace(t *testing.T) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	pool, spans := testkit.Postgres(t), tracetest.NewInMemoryExporter()
	tracer := platform.NewTracer("worker", spans, 100)
	s := NewEventSaver(pool, "", platform.Topics{}, slog.New(slog.DiscardHandler), tracer, prometheus.NewRegistry())
	caller := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	traced, err := platform.NewRecord(trace.ContextWithSpanContext(t.Context(), caller), "", &exchangev1.Events{CommandOffset: 0})
	if err != nil {
		t.Fatal(err)
	}
	tick := eventRecord(t, 1, &exchangev1.Events{CommandOffset: 1})

	for range 2 { // Kafka may deliver a record twice, but it is saved only once.
		if err := s.save(t.Context(), []*kgo.Record{traced, tick}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tracer.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}

	got := spans.GetSpans()
	if len(got) != 1 {
		t.Fatalf("got %d spans, want 1", len(got))
	}
	if got[0].SpanContext.TraceID() != caller.TraceID() || got[0].Parent.SpanID() != caller.SpanID() {
		t.Errorf("span belongs to %s, want the caller's trace", got[0].Parent.TraceID())
	}
}

func TestSave_AFailureHalfwaySavesNothing(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	user, id := depositRow(t, pool)
	s := newSaver(pool, "", platform.Topics{})
	good := engine.New(markets.Default()).Apply(depositCommand(user, id, 500), 0, 1000)
	unbalanced := &exchangev1.Events{CommandOffset: 1, Events: []*exchangev1.Event{{Kind: &exchangev1.Event_MoneyMoved{
		MoneyMoved: &exchangev1.MoneyMoved{Reason: "bug", Entries: []*exchangev1.LedgerEntry{{Account: "a", Amount: 1}}},
	}}}}

	if err := s.save(t.Context(), []*kgo.Record{eventRecord(t, 0, good), eventRecord(t, 1, unbalanced)}); err == nil {
		t.Fatal("error = nil, want an error")
	}
	if got := load(t, pool, user, id); got != (saved{"pending", 0}) {
		t.Errorf("got %+v, want nothing saved", got)
	}
}

func TestSave_NoticesMissingRecords(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	s := newSaver(pool, "", platform.Topics{})
	if err := s.save(t.Context(), []*kgo.Record{eventRecord(t, 0, &exchangev1.Events{CommandOffset: 0})}); err != nil {
		t.Fatal(err)
	}
	err := s.save(t.Context(), []*kgo.Record{eventRecord(t, 1, &exchangev1.Events{CommandOffset: 2})})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("error = %v, want it to report a missing command", err)
	}
}

func TestSave_ReportsItsPositionOnlyAfterSaving(t *testing.T) {
	pool, reg := testkit.Postgres(t), prometheus.NewRegistry()
	s := NewEventSaver(pool, "", platform.Topics{}, slog.New(slog.DiscardHandler), noop.NewTracerProvider(), reg)
	position := func() float64 {
		families, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range families {
			if f.GetName() == "kafka_position_timestamp_seconds" {
				return f.GetMetric()[0].GetGauge().GetValue()
			}
		}
		return 0
	}

	first := eventRecord(t, 0, &exchangev1.Events{CommandOffset: 0, TimeMs: 1000})
	if err := s.save(t.Context(), []*kgo.Record{first}); err != nil {
		t.Fatal(err)
	}
	second := eventRecord(t, 1, &exchangev1.Events{CommandOffset: 1, TimeMs: 2000})
	gap := eventRecord(t, 2, &exchangev1.Events{CommandOffset: 5, TimeMs: 9000})
	if err := s.save(t.Context(), []*kgo.Record{second, gap}); err == nil {
		t.Fatal("the gap wasn't noticed")
	}

	if got := position(); got != 1 {
		t.Errorf("position = %v, want 1: the second batch wasn't saved", got)
	}
}

func TestSave_RecordsARejection(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	user, id := depositRow(t, pool)
	events := engine.New(markets.Default()).Apply(depositCommand(user, id, -1), 0, 1000)
	if err := newSaver(pool, "", platform.Topics{}).save(t.Context(), []*kgo.Record{eventRecord(t, 0, events)}); err != nil {
		t.Fatal(err)
	}
	if got := load(t, pool, user, id); got != (saved{"rejected", 0}) {
		t.Errorf("got %+v, want rejected", got)
	}
}

func TestRun_ABadRecordStopsConsumptionUntilARestartCanContinue(t *testing.T) {
	t.Parallel()
	pool := testkit.Postgres(t)
	broker, topics := testkit.Kafka(t)
	client, err := platform.NewKafka(broker)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	user, id := depositRow(t, pool)
	good := engine.New(markets.Default()).Apply(depositCommand(user, id, 500), 0, 1000)
	if err := platform.Publish(t.Context(), client, topics.Events, good); err != nil {
		t.Fatal(err)
	}
	s := newSaver(pool, broker, topics)
	s.retryDelay = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	eventually(t, func() bool { return load(t, pool, user, id).status == "completed" })

	bad := &kgo.Record{Topic: topics.Events, Value: []byte{0xff}}
	if err := client.ProduceSync(t.Context(), bad).FirstErr(); err != nil {
		t.Fatal(err)
	}
	if err := platform.Publish(t.Context(), client, topics.Events, &exchangev1.Events{CommandOffset: 1}); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() bool { return testutil.ToFloat64(s.failed) >= 2 }) // It keeps reporting the problem.
	p, err := db.New(pool).GetEventProgress(t.Context(), consumerName)
	if err != nil || p.RecordOffset != 0 {
		t.Errorf("progress = %+v, %v; want it to stop before the bad record", p, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() = %v after a normal stop", err)
	}
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}
