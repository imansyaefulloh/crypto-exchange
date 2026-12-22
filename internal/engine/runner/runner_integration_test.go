//go:build integration

package runner_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

func deposit(id string, amount int64) *exchangev1.Command {
	return &exchangev1.Command{UserId: "ana", Action: &exchangev1.Command_Deposit{
		Deposit: &exchangev1.Deposit{DepositId: id, Amount: amount},
	}}
}

type fixture struct {
	client *kgo.Client // sends commands and reads events
	cfg    runner.Config
	topics platform.Topics
	runner *runner.Runner
	stop   func() error
}

func start(t *testing.T) *fixture {
	t.Helper()
	broker, topics := testkit.Kafka(t)
	client, err := platform.NewKafka(broker, kgo.ConsumeTopics(topics.Events))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	f := &fixture{client: client, topics: topics, cfg: runner.Config{
		Brokers: broker, Topics: topics, Markets: markets.Default(), Store: runner.Store{Dir: t.TempDir()}, SnapshotEvery: time.Hour,
		Log: slog.New(slog.DiscardHandler), Tracer: noop.NewTracerProvider(),
	}}
	f.start(t)
	return f
}

// newRunner is like a new process: it starts without any metrics.
func (f *fixture) newRunner() *runner.Runner {
	f.cfg.Metrics = prometheus.NewRegistry()
	return runner.New(f.cfg)
}

// start runs an engine, also after an earlier one has stopped.
func (f *fixture) start(t *testing.T) {
	t.Helper()
	f.runner = f.newRunner()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	r := f.runner
	go func() { done <- r.Run(ctx) }()
	f.stop = func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(15 * time.Second):
			return errors.New("the runner didn't stop")
		}
	}
}

func (f *fixture) send(t *testing.T, cmds ...*exchangev1.Command) {
	t.Helper()
	for _, cmd := range cmds {
		if err := platform.Publish(t.Context(), f.client, f.topics.Commands, cmd); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) available(t *testing.T, user string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	a, err := runner.QueryServer{Runner: f.runner}.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: user})
	if err != nil {
		t.Fatal(err)
	}
	return a.GetAvailable()
}

func (f *fixture) read(t *testing.T, n int) []*exchangev1.Events {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var all []*exchangev1.Events
	for len(all) < n {
		fetches := f.client.PollFetches(ctx)
		if err := ctx.Err(); err != nil {
			t.Fatalf("got %d records, want %d", len(all), n)
		}
		for _, rec := range fetches.Records() {
			var ev exchangev1.Events
			if err := proto.Unmarshal(rec.Value, &ev); err != nil {
				t.Fatal(err)
			}
			all = append(all, &ev)
		}
	}
	return all
}

func TestRunner_PublishesOneRecordPerCommandInOrder(t *testing.T) {
	t.Parallel()
	f := start(t)
	for i, id := range []string{"a", "b"} {
		if err := platform.Publish(t.Context(), f.client, f.topics.Commands, deposit(id, int64(i+1))); err != nil {
			t.Fatal(err)
		}
	}
	// Nobody should be able to stop the exchange with a broken message.
	garbage := &kgo.Record{Topic: f.topics.Commands, Value: []byte{0xff, 0xff}}
	if err := f.client.ProduceSync(t.Context(), garbage).FirstErr(); err != nil {
		t.Fatal(err)
	}
	if err := platform.Publish(t.Context(), f.client, f.topics.Commands, deposit("a", 1)); err != nil {
		t.Fatal(err)
	}

	got := f.read(t, 4)

	for i, ev := range got {
		if ev.GetCommandOffset() != int64(i) {
			t.Errorf("record %d belongs to command %d", i, ev.GetCommandOffset())
		}
	}
	if id := got[1].GetEvents()[0].GetDepositCompleted().GetDepositId(); id != "b" {
		t.Errorf("second record completes %q, want b", id)
	}
	if reason := got[2].GetEvents()[0].GetCommandRejected().GetReason(); reason != "invalid_command" {
		t.Errorf("garbage was rejected with %q", reason)
	}
	if n := len(got[3].GetEvents()); n != 0 {
		t.Errorf("a repeated deposit produced %d events", n)
	}
	if err := f.stop(); err != nil {
		t.Errorf("Run() = %v after a normal stop", err)
	}
}

func TestRunner_FinishesItsWorkBeforeStopping(t *testing.T) {
	t.Parallel()
	f := start(t)
	const n = 500
	for i := range n {
		record, err := platform.NewRecord(t.Context(), f.topics.Commands, deposit(string(rune('a'+i%26))+time.Duration(i).String(), 1))
		if err != nil {
			t.Fatal(err)
		}
		f.client.Produce(t.Context(), record, nil)
	}
	if err := f.client.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.read(t, 1) // The runner is now in the middle of its work.
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}

	// Everything the engine applied must have been published.
	f2, err := platform.NewKafka(f.cfg.Brokers, kgo.ConsumeTopics(f.topics.Events))
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()
	f.client = f2
	applied := int(f.runner.Engine().Offset()) + 1
	got := f.read(t, applied)
	if len(got) != applied {
		t.Errorf("%d commands applied, but %d records published", applied, len(got))
	}
}

func TestQuery_SeesOnlyFinishedCommands(t *testing.T) {
	t.Parallel()
	f := start(t)
	const n = 300
	for i := range n {
		record, err := platform.NewRecord(t.Context(), f.topics.Commands, deposit(time.Duration(i).String(), 1))
		if err != nil {
			t.Fatal(err)
		}
		f.client.Produce(t.Context(), record, nil)
	}

	// The race detector watches while queries and commands run together.
	server := runner.QueryServer{Runner: f.runner}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for {
		a, err := server.GetAccount(ctx, &exchangev1.GetAccountRequest{UserId: "ana"})
		if err != nil {
			t.Fatal(err)
		}
		if a.GetAvailable() != a.GetCommandOffset()+1 {
			t.Fatalf("available %d at offset %d: they don't belong together", a.GetAvailable(), a.GetCommandOffset())
		}
		if a.GetAvailable() == n {
			break
		}
	}
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
	stopped, cancelStopped := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancelStopped()
	if _, err := server.GetAccount(stopped, &exchangev1.GetAccountRequest{}); err == nil {
		t.Error("a query succeeded although the engine had stopped")
	}
}
