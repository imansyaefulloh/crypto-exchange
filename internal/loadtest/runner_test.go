package loadtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeExchange answers like our API. Its faults are what the load test must find.
type fakeExchange struct {
	mu     sync.Mutex
	keys   map[string]string // idempotency keys and their orders
	orders []string
	live   chan string

	failFirst           bool // answers the first try of each order with an error, after saving it
	mute                bool // sends no live results
	lose, repeat, short bool // spoils the first order in the history
	full                bool // refuses live connections
}

func (f *fakeExchange) serve(t *testing.T) string {
	t.Helper()
	f.keys, f.live = map[string]string{}, make(chan string, 1000)
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, body string) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "__Host-session", Value: "secret", Path: "/", Secure: true})
		reply(w, 200, `{}`)
	})
	mux.HandleFunc("GET /api/v1/account", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, `{"available":"9000.000000"}`) })
	mux.HandleFunc("POST /api/v1/orders", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("__Host-session"); err != nil || c.Value != "secret" {
			reply(w, 401, `{"error":{"code":"not_logged_in"}}`)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			reply(w, 415, `{"error":{"code":"unsupported_media_type"}}`)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		key := r.Header.Get("Idempotency-Key")
		id, known := f.keys[key]
		if !known {
			id = fmt.Sprintf("order-%04d", len(f.orders))
			f.keys[key], f.orders = id, append(f.orders, id)
			if !f.mute {
				f.live <- id
			}
			if f.failFirst {
				reply(w, 503, `{"error":{"code":"unavailable"}}`)
				return
			}
		}
		reply(w, 202, `{"id":"`+id+`"}`)
	})
	mux.HandleFunc("GET /api/v1/orders", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		items := []order{}
		for _, id := range slices.Backward(f.orders) {
			items = append(items, order{ID: id, Filled: "0.001", Status: "filled", CreatedAt: time.Now()})
		}
		if f.lose {
			items = items[:len(items)-1]
		}
		if f.repeat {
			items = append(items, order{ID: "order-extra", Filled: "0.001", Status: "filled", CreatedAt: time.Now()})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "next": nil})
	})
	mux.HandleFunc("GET /api/v1/fills", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		items := []fill{}
		for i, id := range f.orders {
			if f.short && i == 0 {
				continue
			}
			items = append(items, fill{OrderID: id, Quantity: "0.001", CreatedAt: time.Now()})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "next": nil})
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		if f.full {
			reply(w, 429, "Too Many Requests")
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		_, _, _ = conn.Read(r.Context())
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"type":"subscribed","channel":"account"}`))
		for {
			select {
			case <-t.Context().Done():
				return
			case id := <-f.live:
				for _, status := range []string{"open", "filled"} {
					_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"type":"data","channel":"account","data":{"type":"order","order":{"id":"`+id+`","status":"`+status+`"}}}`))
				}
			}
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func run(t *testing.T, f *fakeExchange) *Report {
	t.Helper()
	report, err := Run(t.Context(), Config{
		URL: f.serve(t), Rate: 100, Duration: 200 * time.Millisecond, Settle: 300 * time.Millisecond,
		Accounts: []Account{{"ana@example.com", "pw"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestRun_MeasuresEveryOrder(t *testing.T) {
	t.Parallel()
	r := run(t, &fakeExchange{})

	if r.Accepted != 20 || r.Saved != 20 || len(r.Results) != 20 || len(r.Responses) != 20 || r.NoLiveResult != 0 {
		t.Errorf("unexpected report:\n%s", r)
	}
	if p := r.Problems(); len(p) != 0 {
		t.Errorf("problems = %v", p)
	}
}

func TestRun_TriesAgainWithTheSameKey(t *testing.T) {
	t.Parallel()
	r := run(t, &fakeExchange{failFirst: true})

	if r.Accepted != 20 || r.Retries != 20 || len(r.Problems()) != 0 {
		t.Errorf("unexpected report:\n%s", r)
	}
}

func TestRun_FindsFaults(t *testing.T) {
	t.Parallel()
	if r := run(t, &fakeExchange{mute: true}); r.NoLiveResult != 20 || len(r.Problems()) != 0 {
		t.Errorf("without live results:\n%s", r)
	}
	if r := run(t, &fakeExchange{lose: true}); r.Lost != 1 {
		t.Errorf("with a lost order:\n%s", r)
	}
	if r := run(t, &fakeExchange{repeat: true}); r.Repeated != 1 {
		t.Errorf("with a repeated order:\n%s", r)
	}
	if r := run(t, &fakeExchange{short: true}); r.WrongFills != 1 {
		t.Errorf("with a missing fill:\n%s", r)
	}
}

// The exchange allows 20 live connections per address. A browser tab can use
// one of them, and the test once waited forever for the last user.
func TestRun_StopsWhenLiveConnectionsAreRefused(t *testing.T) {
	t.Parallel()
	f := &fakeExchange{full: true}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := Run(ctx, Config{
		URL: f.serve(t), Rate: 100, Duration: 200 * time.Millisecond, Settle: 300 * time.Millisecond,
		Accounts: []Account{{"ana@example.com", "pw"}},
	})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Errorf("error = %v, want the reason", err)
	}
	if len(f.orders) != 0 {
		t.Errorf("%d orders were sent, although nobody could measure them", len(f.orders))
	}
}
