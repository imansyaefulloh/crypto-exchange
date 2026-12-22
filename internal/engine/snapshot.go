package engine

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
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
func Restore(markets []Market, data []byte) (*Engine, error) {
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
	e := &Engine{state: s.State}
	saved := len(e.Markets)
	e.connect(markets)
	if len(markets) < saved || len(e.Markets) != len(markets) {
		return nil, errors.New("read snapshot: it has a market that no longer exists")
	}
	for o := range e.Orders.bySeq() {
		if e.Markets[o.Symbol] == nil || e.Accounts[o.UserID] == nil || e.Accounts[o.UserID].Holdings[o.Symbol] == nil {
			return nil, fmt.Errorf("read snapshot: order %s belongs to nobody", o.ID)
		}
		// Older snapshots don't have this counter.
		e.OrderSeq = max(e.OrderSeq, o.Seq)
		e.rest(e.Markets[o.Symbol], e.Accounts[o.UserID].Holdings[o.Symbol], o)
	}
	return e, nil
}

// connect adds the fixed settings to the markets, and creates new markets.
func (e *Engine) connect(markets []Market) {
	for _, cfg := range markets {
		m := newMarket(&cfg)
		if old := e.Markets[cfg.Symbol]; old != nil {
			m.Index, m.Mark, m.Basis, m.Last, m.Trades = old.Index, old.Mark, old.Basis, old.Last, old.Trades
			m.PremiumSum, m.PremiumCount, m.FundingAt = old.PremiumSum, old.PremiumCount, old.FundingAt
		}
		e.Markets[cfg.Symbol] = m
	}
}

// openOrders finds orders by id. A snapshot saves them as a list, oldest first.
// Adding them in that order rebuilds the book exactly, so the book itself
// doesn't have to be saved.
type openOrders map[string]*order

// Only older snapshots contain orders with the same number. The id then decides,
// because a map gives its values in random order.
func (all openOrders) bySeq() iter.Seq[*order] {
	return slices.Values(slices.SortedFunc(maps.Values(all), func(a, b *order) int {
		return cmp.Or(cmp.Compare(a.Seq, b.Seq), cmp.Compare(a.ID, b.ID))
	}))
}

// MarshalJSON saves the orders as a list.
func (all openOrders) MarshalJSON() ([]byte, error) {
	return json.Marshal(slices.AppendSeq([]*order{}, all.bySeq()))
}

// UnmarshalJSON is the opposite of MarshalJSON.
func (all *openOrders) UnmarshalJSON(data []byte) error {
	var list []*order
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*all = openOrders{}
	for _, o := range list {
		(*all)[o.ID] = o
	}
	return nil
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
