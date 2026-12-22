// Package runner connects the engine to Kafka. It does everything that the
// engine itself must not do: networking, logging, and waiting.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/platform"
)

// publishTimeout limits how long finishing a batch may take, also during
// shutdown.
const publishTimeout = 8 * time.Second

// measureEvery is the time between two looks at the open positions.
const measureEvery = 10 * time.Second

// Config is what a runner needs.
type Config struct {
	Brokers string
	Topics  platform.Topics
	Markets []engine.Market
	Store   Store
	// SnapshotEvery is the time between two snapshots.
	SnapshotEvery time.Duration
	Log           *slog.Logger
	Tracer        trace.TracerProvider
	Metrics       prometheus.Registerer
}

// Runner feeds commands to an engine and publishes what happens.
type Runner struct {
	cfg     Config
	tracer  trace.Tracer
	metrics *metrics
	engine  *engine.Engine
	// queries carries functions that want to read the engine.
	queries chan func()

	// published is the last command whose events were in Kafka at the start.
	published int64
	// replayUntil is the last command that was waiting at the start.
	replayUntil int64
}

// New returns a runner. Call Run to start it.
func New(cfg Config) *Runner {
	return &Runner{
		cfg: cfg, tracer: cfg.Tracer.Tracer("crypto-exchange/engine"), metrics: newMetrics(cfg.Metrics, cfg.Markets),
		queries: make(chan func()),
	}
}

// Engine returns the engine. Use it only after Run has returned.
func (r *Runner) Engine() *engine.Engine { return r.engine }

// Run restores the engine and applies commands until ctx is cancelled. It
// returns an error when it can't publish the results. The program must then
// restart, because the engine in memory is ahead of what the others know.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.recover(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("recover: %w", err)
	}
	client, err := platform.NewKafka(r.cfg.Brokers, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		r.cfg.Topics.Commands: {0: kgo.NewOffset().At(r.engine.Offset() + 1)},
	}))
	if err != nil {
		return err
	}
	defer client.Close()
	if err := r.loop(ctx, client); err != nil {
		return err
	}
	// Everything is published now, so this state is safe to continue from.
	return r.snapshot()
}

func (r *Runner) snapshot() error {
	data, err := r.engine.Snapshot()
	if err != nil {
		return fmt.Errorf("make snapshot: %w", err)
	}
	return r.cfg.Store.Save(data)
}

func (r *Runner) loop(ctx context.Context, client *kgo.Client) error {
	tick := time.NewTicker(r.cfg.SnapshotEvery)
	defer tick.Stop()
	measure := time.NewTicker(measureEvery)
	defer measure.Stop()
	r.metrics.positions(r.engine)
	batches := make(chan kgo.Fetches)
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		for {
			fetches := client.PollFetches(ctx)
			select {
			case batches <- fetches:
			case <-ctx.Done():
				return nil
			}
		}
	})
	// This is the only goroutine that uses the engine.
	group.Go(func() error {
		for {
			// Until the replay is finished, our balances are old. Nothing can
			// be received from a nil channel, so queries wait.
			queries := r.queries
			if r.engine.Offset() < r.replayUntil {
				queries = nil
			}
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				// The old snapshot is still there, so this can wait.
				if err := r.snapshot(); err != nil {
					r.cfg.Log.ErrorContext(ctx, "no new snapshot", "error", err)
				}
			case <-measure.C:
				r.metrics.positions(r.engine)
			case query := <-queries:
				query()
			case fetches := <-batches:
				if ctx.Err() != nil {
					return nil
				}
				if err := fetches.Err(); err != nil {
					return fmt.Errorf("read commands: %w", err)
				}
				if err := r.applyAll(ctx, client, fetches.Records()); err != nil {
					return err
				}
			}
		}
	})
	return group.Wait()
}

// applyAll applies a batch of commands and waits until Kafka has stored all the
// results. Waiting once per batch is much faster than once per command.
func (r *Runner) applyAll(ctx context.Context, client *kgo.Client, records []*kgo.Record) error {
	// A shutdown must not interrupt a batch halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishTimeout)
	defer cancel()
	var results kgo.FirstErrPromise
	var failed error
	for _, record := range records {
		if failed = r.apply(ctx, client, record, results.Promise()); failed != nil {
			break
		}
	}
	if err := errors.Join(failed, results.Err()); err != nil {
		return fmt.Errorf("publish events: %w", err)
	}
	return nil
}

func (r *Runner) apply(ctx context.Context, client *kgo.Client, record *kgo.Record, done func(*kgo.Record, error)) error {
	ctx = platform.RecordContext(ctx, record)
	// After a restart, everyone has already seen the first results. A replay
	// must not show up in old traces either.
	replayed := record.Offset <= r.published
	if !replayed {
		var span trace.Span
		ctx, span = r.tracer.Start(ctx, "engine.apply", trace.WithSpanKind(trace.SpanKindConsumer))
		defer span.End()
	}

	var cmd exchangev1.Command
	if err := proto.Unmarshal(record.Value, &cmd); err != nil {
		// The engine rejects an empty command. Skipping the record instead
		// would leave a gap that looks like a lost message.
		r.cfg.Log.ErrorContext(ctx, "unreadable command", "offset", record.Offset, "error", err)
		cmd.Reset()
	}
	start := time.Now()
	events := r.engine.Apply(&cmd, record.Offset, record.Timestamp.UnixMilli())
	if events == nil || replayed {
		done(record, nil)
		return nil
	}
	r.metrics.applied(&cmd, time.Since(start), events)
	return platform.Produce(ctx, client, r.cfg.Topics.Events, events, done)
}
