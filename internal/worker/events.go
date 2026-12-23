package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/platform"
)

const (
	consumerName = "worker"
	// batchSize is the number of records saved in one transaction. Committing
	// is slow, so doing it once per record would limit us.
	batchSize = 200
	// Under light load, records arrive one by one. Kafka collects them for this
	// long, unless there are many, so that they can share a transaction. The
	// live results don't wait: the API reads them from Kafka itself.
	collectFor   = 100 * time.Millisecond
	collectBytes = 64 << 10
)

// EventSaver copies what the engine decided into the database.
type EventSaver struct {
	db         *pgxpool.Pool
	broker     string
	topics     platform.Topics
	log        *slog.Logger
	tracer     trace.Tracer
	failed     prometheus.Counter
	position   platform.KafkaPosition
	retryDelay time.Duration
}

// NewEventSaver returns a saver that reads the events topic.
func NewEventSaver(pool *pgxpool.Pool, broker string, topics platform.Topics, log *slog.Logger,
	tracer trace.TracerProvider, reg prometheus.Registerer,
) *EventSaver {
	failed := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "event_saves_failed_total", Help: "Failed attempts to save engine events.",
	})
	reg.MustRegister(failed)
	return &EventSaver{db: pool, broker: broker, topics: topics, log: log, failed: failed,
		position: platform.NewKafkaPosition(reg),
		tracer:   tracer.Tracer("crypto-exchange/worker"), retryDelay: time.Second}
}

// Run saves events until ctx is cancelled. When saving fails, it tries the same
// records again and never skips one: a gap in the ledger is worse than a delay.
func (s *EventSaver) Run(ctx context.Context) error {
	var next int64
	if !s.retry(ctx, func() error {
		p, err := progress(ctx, db.New(s.db))
		next = p.RecordOffset + 1
		return err
	}) {
		return nil
	}
	client, err := platform.NewKafka(s.broker, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		s.topics.Events: {0: kgo.NewOffset().At(next)},
	}), kgo.FetchMinBytes(collectBytes), kgo.FetchMaxWait(collectFor))
	if err != nil {
		return err
	}
	defer client.Close()

	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err := fetches.Err(); err != nil {
			return fmt.Errorf("read events: %w", err)
		}
		for records := range slices.Chunk(fetches.Records(), batchSize) {
			if !s.retry(ctx, func() error { return s.save(ctx, records) }) {
				return nil
			}
		}
	}
}

// retry calls f until it succeeds. It returns false when ctx ended first.
func (s *EventSaver) retry(ctx context.Context, f func() error) bool {
	for {
		err := f()
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		s.failed.Inc()
		s.log.ErrorContext(ctx, "save events, will retry", "error", err)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.retryDelay):
		}
	}
}

// save stores a batch and our new position together. Kafka may deliver a record
// more than once, but the position tells us what is already saved. That is how
// "at least once" becomes "exactly once".
func (s *EventSaver) save(ctx context.Context, records []*kgo.Record) error {
	var savedMs int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := progress(ctx, db.New(tx))
		if err != nil {
			return err
		}
		var w writes
		q := db.New(&w)
		for _, record := range records {
			var events exchangev1.Events
			if err := proto.Unmarshal(record.Value, &events); err != nil {
				return fmt.Errorf("unreadable events at offset %d: %w", record.Offset, err)
			}
			p.RecordOffset = max(p.RecordOffset, record.Offset)
			if events.GetCommandOffset() <= p.CommandOffset {
				continue
			}
			// The engine publishes one record for every command.
			if events.GetCommandOffset() != p.CommandOffset+1 {
				return fmt.Errorf("events of command %d are missing: got command %d", p.CommandOffset+1, events.GetCommandOffset())
			}
			w.command = events.GetCommandOffset()
			if err := s.saveRecord(ctx, q, record, &events); err != nil {
				return fmt.Errorf("events of command %d: %w", events.GetCommandOffset(), err)
			}
			p.CommandOffset = events.GetCommandOffset()
			savedMs = events.GetTimeMs()
		}
		if err := q.SetEventProgress(ctx, db.SetEventProgressParams{
			Consumer: consumerName, RecordOffset: p.RecordOffset, CommandOffset: p.CommandOffset,
		}); err != nil {
			return err
		}
		return w.send(ctx, tx)
	})
	if err == nil && savedMs > 0 {
		s.position.Set(savedMs)
	}
	return err
}

// saveRecord prepares the rows for one command, as the last step of its trace.
func (s *EventSaver) saveRecord(ctx context.Context, q *db.Queries, record *kgo.Record, events *exchangev1.Events) error {
	ctx, span := s.tracer.Start(platform.RecordContext(ctx, record), "worker.save", trace.WithSpanKind(trace.SpanKindConsumer))
	err := saveEvents(ctx, q, events)
	platform.EndSpan(span, err)
	return err
}

func progress(ctx context.Context, q *db.Queries) (db.GetEventProgressRow, error) {
	p, err := q.GetEventProgress(ctx, consumerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.GetEventProgressRow{RecordOffset: -1, CommandOffset: -1}, nil
	} else if err != nil {
		return p, fmt.Errorf("read progress: %w", err)
	}
	return p, nil
}

func saveEvents(ctx context.Context, q *db.Queries, events *exchangev1.Events) error {
	at := time.UnixMilli(events.GetTimeMs())
	for i, ev := range events.GetEvents() {
		var err error
		switch kind := ev.GetKind().(type) {
		case *exchangev1.Event_DepositCompleted:
			err = finishDeposit(ctx, q, kind.DepositCompleted.GetDepositId(), "completed", at)
		case *exchangev1.Event_CommandRejected:
			err = finishDeposit(ctx, q, kind.CommandRejected.GetRequestId(), "rejected", at)
		case *exchangev1.Event_OrderChanged:
			err = saveOrder(ctx, q, events.GetCommandOffset(), at, kind.OrderChanged)
		case *exchangev1.Event_Trade:
			if err = saveTrade(ctx, q, at, kind.Trade); err == nil {
				err = saveFills(ctx, q, at, kind.Trade)
			}
		case *exchangev1.Event_LiquidationChanged:
			err = saveLiquidation(ctx, q, events.GetCommandOffset(), at, kind.LiquidationChanged)
		case *exchangev1.Event_TriggerChanged:
			err = saveTrigger(ctx, q, events.GetCommandOffset(), at, kind.TriggerChanged)
		case *exchangev1.Event_FundingSettled:
			err = saveFundingRate(ctx, q, at, kind.FundingSettled)
		case *exchangev1.Event_FundingPaid:
			err = saveFundingPayment(ctx, q, at, kind.FundingPaid)
		case *exchangev1.Event_MoneyMoved:
			err = ledger.Record(ctx, q, events.GetCommandOffset(), int32(i), at, kind.MoneyMoved)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
