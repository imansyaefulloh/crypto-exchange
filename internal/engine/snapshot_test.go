package engine

import (
	"reflect"
	"strings"
	"testing"
)

func TestSnapshot_RestoresIdenticalState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.apply(deposit("ana", "d1", 9_007_199_254_740_993)) // Too large for a float.
	h.apply(deposit("ben", "d2", 1))

	data, err := h.e.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(data)
	if err != nil {
		t.Fatal(err)
	}

	h.e.events = nil // Belongs to the last command, not to the state.
	if !reflect.DeepEqual(restored, h.e) {
		t.Errorf("restored engine differs:\n got %+v\nwant %+v", restored, h.e)
	}
	// It must also still recognize a repeated deposit.
	restored.Apply(deposit("ana", "d1", 5), 2, h.now)
	if got := restored.Account("ana").Available; got != 9_007_199_254_740_993 {
		t.Errorf("available = %d after a repeated deposit", got)
	}
}

func TestRestore_RefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	good, err := New().Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"another version": strings.Replace(string(good), `"version":1`, `"version":999`, 1),
		"unknown field":   strings.Replace(string(good), `"now"`, `"surprise"`, 1),
		"cut off":         string(good[:len(good)/2]),
		"empty":           "",
	} {
		if _, err := Restore([]byte(data)); err == nil {
			t.Errorf("%s: error = nil, want an error", name)
		}
	}
}
