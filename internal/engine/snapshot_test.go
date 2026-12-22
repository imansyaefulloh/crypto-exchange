package engine

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSnapshot_RestoresIdenticalState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d1", 900_719_925_474_099))
	h.apply(deposit("ben", "d2", 100_000*usdt))
	// Two orders at one price: the older one must stay first.
	h.apply(limit("ben", "o1", btc, buy, 590_000, 10))
	h.apply(limit("ben", "o2", btc, buy, 590_000, 20))
	h.apply(limit("ben", "o3", eth, sell, 310_000, 30))
	h.apply(limit("ben", "o4", btc, buy, 595_000, 40))
	h.apply(deposit("cat", "d3", 100_000*usdt))
	h.apply(limit("cat", "c1", btc, sell, 595_000, 15)) // Now there are positions too.

	data, err := h.e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(testMarkets, data)
	if err != nil {
		t.Fatal(err)
	}

	h.e.events, h.e.touched, h.e.moved = nil, nil, nil // Belongs to the last command, not to the state.
	if !reflect.DeepEqual(restored, h.e) {
		t.Errorf("restored engine differs:\n got %+v\nwant %+v", restored, h.e)
	}
	// It must also still recognize a repeated deposit.
	restored.Apply(deposit("ana", "d1", 5), h.offset, h.now)
	if got := restored.Account("ana").Available; got != 900_719_925_474_099 {
		t.Errorf("available = %d after a repeated deposit", got)
	}
}

func TestRestore_RefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	good, err := New(testMarkets).Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"another version": strings.Replace(string(good), `"version":1`, `"version":999`, 1),
		"unknown field":   strings.Replace(string(good), `"now"`, `"surprise"`, 1),
		"cut off":         string(good[:len(good)/2]),
		"empty":           "",
	} {
		if _, err := Restore(testMarkets, []byte(data)); err == nil {
			t.Errorf("%s: error = nil, want an error", name)
		}
	}
}

// The sample was written by an older engine, in the middle of a liquidation. If
// this fails, a new release couldn't start with the data that is already there.
func TestRestore_ReadsOlderSnapshots(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/snapshot-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	e, err := Restore(testMarkets, data)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, e: e, offset: e.LastCommand + 1, now: e.Now}
	if v := e.Account("long").Positions[0]; v.Size != 70 || !v.Closing {
		t.Errorf("position = %+v, want the rest of a liquidation", v)
	}
	if used := e.Markets[btc].bids.best(); used == nil || used.ID != "resting" {
		t.Errorf("best order = %+v", used)
	}
	if e.newID() != "0000000f-4240-7000-8000-000000000002" {
		t.Error("the engine would use an id twice")
	}
	h.apply(limit("short", "bid", btc, buy, 540_000, 100))
	h.tick(540_000)
	h.wantPosition("long", btc, position{})
}
