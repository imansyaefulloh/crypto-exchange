//go:build integration

package runner_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"

	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/platform"
)

func TestRecovery_ContinuesWithoutPublishingAgain(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.send(t, deposit("a", 1), deposit("b", 2))
	f.read(t, 2)
	if err := f.stop(); err != nil { // This also saves a snapshot.
		t.Fatal(err)
	}
	withSnapshot := f.cfg.Store
	withoutSnapshot := runner.Store{Dir: t.TempDir()}

	want := int64(3)
	next := int64(2)
	for name, store := range map[string]runner.Store{"snapshot": withSnapshot, "only Kafka": withoutSnapshot} {
		f.cfg.Store = store
		f.send(t, deposit("while stopped, "+name, 10))
		f.start(t)

		// Only the new command may appear.
		if got := f.read(t, 1); len(got) != 1 || got[0].GetCommandOffset() != next {
			t.Errorf("%s: got %d records, the first for command %d; want only %d", name, len(got), got[0].GetCommandOffset(), next)
		}
		next++
		want += 10
		if got := f.available(t, "ana"); got != want {
			t.Errorf("%s: available = %d, want %d", name, got, want)
		}
		if err := f.stop(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecovery_QueriesWaitUntilReplayIsFinished(t *testing.T) {
	t.Parallel()
	f := start(t)
	const n = 1500
	for i := range n {
		record, err := platform.NewRecord(t.Context(), f.topics.Commands, deposit(time.Duration(i).String(), 1))
		if err != nil {
			t.Fatal(err)
		}
		f.client.Produce(t.Context(), record, nil)
	}
	if err := f.client.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}

	f.cfg.Store = runner.Store{Dir: t.TempDir()}
	f.start(t)
	if got := f.available(t, "ana"); got != n {
		t.Errorf("the first answer was %d, want %d: it came before the replay was finished", got, n)
	}
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
}

func TestRecovery_RefusesToStartWhenCommandsAreGone(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.send(t, deposit("a", 1), deposit("b", 2), deposit("c", 3))
	f.read(t, 3)
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
	admin := kadm.NewClient(f.client)

	// Kafka deletes old commands after two days.
	var gone kadm.Offsets
	gone.AddOffset(f.topics.Commands, 0, 2, -1)
	if _, err := admin.DeleteRecords(t.Context(), gone); err != nil {
		t.Fatal(err)
	}
	f.start(t) // The snapshot is newer than that, so this is fine.
	if got := f.available(t, "ana"); got != 6 {
		t.Errorf("available = %d, want 6", got)
	}
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
	snapshot := f.cfg.Store
	f.cfg.Store = runner.Store{Dir: t.TempDir()}
	wantLost(t, f, "no snapshot")

	// Somebody created the topic again, so it is empty.
	f.cfg.Store = snapshot
	if _, err := admin.DeleteTopics(t.Context(), f.topics.Commands); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := platform.EnsureTopics(t.Context(), f.client, f.topics)
		listed, listErr := admin.ListEndOffsets(t.Context(), f.topics.Commands)
		if err == nil && listErr == nil && listed.Error() == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err, listErr, listed.Error())
		}
		time.Sleep(100 * time.Millisecond)
	}
	wantLost(t, f, "new topic")
}

func wantLost(t *testing.T, f *fixture, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := runner.New(f.cfg).Run(ctx); !errors.Is(err, runner.ErrCommandsLost) {
		t.Errorf("%s: error = %v, want ErrCommandsLost", name, err)
	}
}
