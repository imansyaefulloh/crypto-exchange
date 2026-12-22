package runner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/platform"
)

// ErrCommandsLost means Kafka no longer has the commands between the snapshot
// and now. The engine must not start then, because its balances would be wrong.
var ErrCommandsLost = errors.New("kafka no longer has the commands needed to rebuild the state")

// recover loads the snapshot and finds out what happened after it.
func (r *Runner) recover(ctx context.Context) error {
	client, err := platform.NewKafka(r.cfg.Brokers)
	if err != nil {
		return err
	}
	defer client.Close()
	r.engine = engine.New(r.cfg.Markets)
	data, err := r.cfg.Store.Load()
	if err != nil {
		return err
	}
	if data != nil {
		if r.engine, err = engine.Restore(r.cfg.Markets, data); err != nil {
			return err
		}
	}

	admin := kadm.NewClient(client)
	first, err := offset(admin.ListStartOffsets(ctx, r.cfg.Topics.Commands))
	// Kafka needs a moment before it finds a topic that was just created.
	for tries := 0; errors.Is(err, kerr.UnknownTopicOrPartition) && tries < 50 && ctx.Err() == nil; tries++ {
		time.Sleep(100 * time.Millisecond)
		first, err = offset(admin.ListStartOffsets(ctx, r.cfg.Topics.Commands))
	}
	if err != nil {
		return err
	}
	end, err := offset(admin.ListEndOffsets(ctx, r.cfg.Topics.Commands))
	if err != nil {
		return err
	}
	if r.published, err = r.lastPublished(ctx, admin); err != nil {
		return err
	}
	next := r.engine.Offset() + 1
	if next < first {
		return fmt.Errorf("%w: need command %d, but the oldest is %d", ErrCommandsLost, next, first)
	}
	if last := max(next, r.published+1); last > end {
		return fmt.Errorf("%w: command %d is already applied, but the topic ends at %d", ErrCommandsLost, last-1, end)
	}
	r.replayUntil = end - 1
	r.cfg.Log.InfoContext(ctx, "engine recovered",
		"snapshot", r.engine.Offset(), "replay_until", r.replayUntil, "published", r.published)
	return nil
}

// lastPublished returns the last command whose events are already in Kafka.
// It is in the last record of the events topic.
func (r *Runner) lastPublished(ctx context.Context, admin *kadm.Client) (int64, error) {
	topic := r.cfg.Topics.Events
	first, err := offset(admin.ListStartOffsets(ctx, topic))
	if err != nil {
		return 0, err
	}
	end, err := offset(admin.ListEndOffsets(ctx, topic))
	if err != nil {
		return 0, err
	}
	if first == end {
		// Nothing there, or everything is older than the retention time.
		return -1, nil
	}

	reader, err := platform.NewKafka(r.cfg.Brokers, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		topic: {0: kgo.NewOffset().At(end - 1)},
	}))
	if err != nil {
		return 0, err
	}
	defer reader.Close()
	fetches := reader.PollFetches(ctx)
	if err := fetches.Err(); err != nil {
		return 0, fmt.Errorf("read last events: %w", err)
	}
	last := int64(-1)
	for _, record := range fetches.Records() {
		var events exchangev1.Events
		if err := proto.Unmarshal(record.Value, &events); err != nil {
			return 0, fmt.Errorf("read last events: %w", err)
		}
		last = events.GetCommandOffset()
	}
	return last, nil
}

// offset picks the only partition out of Kafka's answer.
func offset(offsets kadm.ListedOffsets, err error) (int64, error) {
	if err = errors.Join(err, offsets.Error()); err != nil {
		return 0, fmt.Errorf("list offsets: %w", err)
	}
	found := int64(0)
	offsets.Each(func(o kadm.ListedOffset) { found = o.Offset })
	return found, nil
}
