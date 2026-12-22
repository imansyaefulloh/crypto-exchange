package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// snapshotVersion must change whenever the meaning of the saved state does.
const snapshotVersion = 1

// ErrSnapshotVersion means that another version of the engine wrote a snapshot.
var ErrSnapshotVersion = errors.New("snapshot has another version")

type snapshot struct {
	Version int   `json:"version"`
	State   state `json:"state"`
}

// Snapshot returns the complete state as bytes.
func (e *Engine) Snapshot() ([]byte, error) {
	return json.Marshal(snapshot{Version: snapshotVersion, State: e.state})
}

// Restore returns an engine with the state from a snapshot.
func Restore(data []byte) (*Engine, error) {
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &version); err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}
	if version.Version != snapshotVersion {
		return nil, fmt.Errorf("%w: got %d, want %d", ErrSnapshotVersion, version.Version, snapshotVersion)
	}
	s := snapshot{State: newState()}
	d := json.NewDecoder(bytes.NewReader(data))
	// A field that we don't know would be lost without anyone noticing.
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}
	return &Engine{state: s.State}, nil
}

type savedID struct {
	ID    string `json:"id"`
	Until int64  `json:"until"`
}

// MarshalJSON saves the ids in order, so that both parts can be rebuilt.
func (r recentIDs) MarshalJSON() ([]byte, error) {
	ids := make([]savedID, 0, len(r.queue))
	for _, id := range r.queue {
		ids = append(ids, savedID{id, r.until[id]})
	}
	return json.Marshal(ids)
}

// UnmarshalJSON is the opposite of MarshalJSON.
func (r *recentIDs) UnmarshalJSON(data []byte) error {
	var ids []savedID
	if err := json.Unmarshal(data, &ids); err != nil {
		return err
	}
	*r = newRecentIDs()
	for _, id := range ids {
		r.until[id.ID] = id.Until
		r.queue = append(r.queue, id.ID)
	}
	return nil
}
