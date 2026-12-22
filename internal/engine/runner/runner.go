// Package runner connects the engine to Kafka. It does everything that the
// engine itself must not do: networking, logging, and waiting.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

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

// Runner feeds commands to an engine and publishes what happens.
type Runner struct {
	engine *engine.Engine
	broker string
	topics platform.Topics
	log    *slog.Logger
	tracer trace.Tracer
	// queries carries functions that want to read the engine.
	queries chan func()
}

// New returns a runner. Nothing else may use the engine while Run is active.
func New(e *engine.Engine, broker string, topics platform.Topics, log *slog.Logger, tp trace.TracerProvider) *Runner {
	return &Runner{engine: e, broker: broker, topics: topics, log: log, tracer: tp.Tracer("crypto-exchange/engine"), queries: make(chan func())}
}

// Engine returns the engine. Use it only after Run has returned.
func (r *Runner) Engine() *engine.Engine { return r.engine }

// Run applies commands until ctx is cancelled. It returns an error when it
// can't publish the results. The program must then restart, because the engine
// in memory is ahead of what the others know.
func (r *Runner) Run(ctx context.Context) error {
	client, err := platform.NewKafka(r.broker, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		r.topics.Commands: {0: kgo.NewOffset().At(r.engine.Offset() + 1)},
	}))
	if err != nil {
		return err
	}
	defer client.Close()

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
			select {
			case <-ctx.Done():
				return nil
			case query := <-r.queries:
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
	ctx, span := r.tracer.Start(platform.RecordContext(ctx, record), "engine.apply")
	defer span.End()

	var cmd exchangev1.Command
	if err := proto.Unmarshal(record.Value, &cmd); err != nil {
		// The engine rejects an empty command. Skipping the record instead
		// would leave a gap that looks like a lost message.
		r.log.ErrorContext(ctx, "unreadable command", "offset", record.Offset, "error", err)
		cmd.Reset()
	}
	events := r.engine.Apply(&cmd, record.Offset, record.Timestamp.UnixMilli())
	if events == nil {
		done(record, nil)
		return nil
	}
	out, err := platform.NewRecord(ctx, r.topics.Events, events)
	if err != nil {
		done(record, err)
		return err
	}
	client.Produce(ctx, out, done)
	return nil
}
