package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/prometheus/client_golang/prometheus"
)

// sessions is a fake login service: tokens are user names.
type sessions struct {
	mu    sync.Mutex
	ended map[string]bool
	err   error
}

func (s *sessions) user(_ context.Context, token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return "", s.err
	}
	if token == "" || s.ended[token] {
		return "", ErrNoSession
	}
	return token, nil
}

func (s *sessions) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func newHub(t *testing.T, change func(*Config)) (*Hub, string, *sessions) {
	t.Helper()
	s := &sessions{ended: map[string]bool{}}
	c := Config{
		Log: slog.New(slog.DiscardHandler), Metrics: prometheus.NewRegistry(), Origin: "https://exchange.test",
		Public:  func(channel string) bool { return strings.HasPrefix(channel, "book:") },
		Token:   func(r *http.Request) string { return r.URL.Query().Get("user") },
		User:    s.user,
		Address: func(*http.Request) string { return "1.2.3.4" },
	}
	if change != nil {
		change(&c)
	}
	h := New(c)
	server := httptest.NewServer(h)
	t.Cleanup(func() {
		h.Close()
		server.Close()
	})
	return h, server.URL, s
}

func dial(t *testing.T, url, user string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.Dial(t.Context(), url+"?user="+user, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(10 << 20)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func send(t *testing.T, conn *websocket.Conn, text string) {
	t.Helper()
	if err := conn.Write(t.Context(), websocket.MessageText, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func receive(t *testing.T, conn *websocket.Conn) message {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var m message
	if err := wsjson.Read(ctx, conn, &m); err != nil {
		t.Fatalf("no message: %v", err)
	}
	return m
}

func subscribe(t *testing.T, conn *websocket.Conn, channel string) {
	t.Helper()
	send(t, conn, `{"op":"subscribe","channel":"`+channel+`"}`)
	if m := receive(t, conn); m.Type != "subscribed" || m.Channel != channel {
		t.Fatalf("answer = %+v, want subscribed to %s", m, channel)
	}
}

func TestHub_SubscribeAndUnsubscribe(t *testing.T) {
	t.Parallel()
	h, url, _ := newHub(t, nil)
	conn := dial(t, url, "")
	subscribe(t, conn, "book:BTC")
	h.Publish("book:ETH", 1)
	h.Publish("book:BTC", 2)
	if m := receive(t, conn); m.Type != "data" || m.Channel != "book:BTC" || string(m.Data) != "2" {
		t.Errorf("got %+v, want only the message for BTC", m)
	}

	send(t, conn, `{"op":"unsubscribe","channel":"book:BTC"}`)
	if m := receive(t, conn); m.Type != "unsubscribed" {
		t.Errorf("answer = %+v", m)
	}
	h.Publish("book:BTC", 3)
	send(t, conn, `{"op":"unsubscribe","channel":"book:BTC"}`)
	if m := receive(t, conn); m.Type != "unsubscribed" {
		t.Errorf("got %+v after unsubscribing", m)
	}
}

func TestHub_NewSubscribersGetTheCurrentState(t *testing.T) {
	t.Parallel()
	h, url, _ := newHub(t, nil)
	h.PublishState("book:BTC", "old")
	h.PublishState("book:BTC", "new")
	conn := dial(t, url, "")
	subscribe(t, conn, "book:BTC")
	if m := receive(t, conn); string(m.Data) != `"new"` {
		t.Errorf("first message = %s, want the current state", m.Data)
	}
	h.PublishState("book:BTC", "new") // Nothing has changed.
	h.PublishState("book:BTC", "newer")
	if m := receive(t, conn); string(m.Data) != `"newer"` {
		t.Errorf("next message = %s, want newer", m.Data)
	}
}

func TestHub_BadMessagesGetAnError(t *testing.T) {
	t.Parallel()
	_, url, _ := newHub(t, nil)
	conn := dial(t, url, "")
	for text, code := range map[string]string{
		`{"op":`:                                 "invalid_message",
		`{"op":"dance","channel":"book:BTC"}`:    "invalid_message",
		`{"op":"subscribe","channel":"secret"}`:  "unknown_channel",
		`{"op":"subscribe","channel":"account"}`: "not_logged_in",
	} {
		send(t, conn, text)
		if m := receive(t, conn); m.Type != "error" || m.Code != code {
			t.Errorf("%s: answer = %+v, want error %s", text, m, code)
		}
	}
	for i := range maxChannels {
		subscribe(t, conn, "book:"+string(rune('a'+i)))
	}
	send(t, conn, `{"op":"subscribe","channel":"book:one-more"}`)
	if m := receive(t, conn); m.Code != "too_many_channels" {
		t.Errorf("answer = %+v, want too_many_channels", m)
	}
	// Much too long: the connection ends.
	send(t, conn, strings.Repeat("x", 2*maxMessageBytes))
	if _, _, err := conn.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
		t.Errorf("error = %v, want message too big", err)
	}
}

func TestHub_AccountMessagesReachOnlyTheirOwner(t *testing.T) {
	t.Parallel()
	asked := make(chan string, 2)
	h, url, _ := newHub(t, func(c *Config) { c.OnAccount = func(user string) { asked <- user } })
	ana, ben := dial(t, url, "ana"), dial(t, url, "ben")
	subscribe(t, ana, "account")
	subscribe(t, ben, "account")
	if first, second := <-asked, <-asked; first+second != "anaben" {
		t.Errorf("asked for the accounts of %s and %s", first, second)
	}
	if !h.Watching("ana") || h.Watching("cat") {
		t.Error("Watching is wrong")
	}
	h.PublishAccount("ana", "for ana")
	h.PublishAccount("ben", "for ben")
	if m := receive(t, ana); m.Channel != "account" || string(m.Data) != `"for ana"` {
		t.Errorf("ana got %+v", m)
	}
	if m := receive(t, ben); string(m.Data) != `"for ben"` {
		t.Errorf("ben got %+v", m)
	}
	// Nobody can ask for the internal name of somebody else's channel.
	send(t, ben, `{"op":"subscribe","channel":"account:ana"}`)
	if m := receive(t, ben); m.Code != "unknown_channel" {
		t.Errorf("answer = %+v, want unknown_channel", m)
	}
}

func TestHub_EndedSessionsLoseTheirStream(t *testing.T) {
	t.Parallel()
	h, url, s := newHub(t, nil)
	ana, ben, visitor := dial(t, url, "ana"), dial(t, url, "ben"), dial(t, url, "")
	subscribe(t, ana, "account")
	subscribe(t, ben, "account")
	subscribe(t, visitor, "book:BTC")

	// We can't tell whether a session ended while Redis is down.
	s.set(func() { s.err = errors.New("redis is down") })
	h.CheckSessions(t.Context())
	s.set(func() { s.err, s.ended["ana"] = nil, true })
	h.CheckSessions(t.Context())

	if _, _, err := ana.Read(t.Context()); websocket.CloseStatus(err) != StatusSessionEnded {
		t.Errorf("ana: error = %v, want a closed connection", err)
	}
	h.PublishAccount("ben", 1)
	h.Publish("book:BTC", 2)
	if m := receive(t, ben); string(m.Data) != "1" {
		t.Errorf("ben got %+v", m)
	}
	if m := receive(t, visitor); string(m.Data) != "2" {
		t.Errorf("the visitor got %+v", m)
	}
}

func TestHub_ASlowClientDoesntDelayOthers(t *testing.T) {
	t.Parallel()
	h, url, _ := newHub(t, nil)
	slow, fast := dial(t, url, ""), dial(t, url, "")
	subscribe(t, slow, "book:BTC") // and then never reads again
	subscribe(t, fast, "book:BTC")
	big := strings.Repeat("x", 100_000)
	for i := range 600 {
		start := time.Now()
		h.Publish("book:BTC", big)
		if took := time.Since(start); took > time.Second {
			t.Fatalf("message %d took %s", i, took)
		}
		receive(t, fast)
	}
	for deadline := time.Now().Add(3 * time.Second); h.clientCount() != 1; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d clients are connected, want only the fast one", h.clientCount())
		}
	}
}

func TestHub_RefusesOtherWebsites(t *testing.T) {
	t.Parallel()
	_, url, _ := newHub(t, nil)
	for origin, ok := range map[string]bool{"https://exchange.test": true, "https://evil.test": false, "null": false} {
		conn, resp, err := websocket.Dial(t.Context(), url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
		if (err == nil) != ok {
			t.Errorf("%s: error = %v, want success %v", origin, err, ok)
		}
		if err == nil {
			_ = conn.CloseNow()
		} else if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", origin, resp.StatusCode)
		}
	}
}

func TestHub_LimitsConnectionsPerAddress(t *testing.T) {
	t.Parallel()
	_, url, _ := newHub(t, nil)
	for range maxPerAddress {
		dial(t, url, "")
	}
	_, resp, err := websocket.Dial(t.Context(), url, nil)
	if err == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("one connection too many: %v, want status 429", err)
	}
}

func TestHub_CloseWaitsForEveryGoroutine(t *testing.T) {
	t.Parallel()
	h, url, _ := newHub(t, nil)
	conn := dial(t, url, "ana")
	subscribe(t, conn, "account")
	closed := make(chan struct{})
	go func() { h.Close(); close(closed) }()
	if _, _, err := conn.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("error = %v, want going away", err)
	}
	select {
	case <-closed: // Close waits for all goroutines, so none are left.
	case <-time.After(5 * time.Second):
		t.Fatal("Close didn't return")
	}
	h.Publish("book:BTC", 1) // must not panic
	if _, _, err := websocket.Dial(t.Context(), url, nil); err == nil {
		t.Error("a closed hub accepted a client")
	}
}

func TestMessage_Shape(t *testing.T) {
	t.Parallel()
	got, err := json.Marshal(message{Type: "data", Channel: "book:BTC", Data: json.RawMessage(`{"bids":[]}`)})
	if want := `{"type":"data","channel":"book:BTC","data":{"bids":[]}}`; err != nil || string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
