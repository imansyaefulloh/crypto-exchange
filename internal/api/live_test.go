package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// This goes through the real routes, cookies, and hub.
func TestLive_AccountNeedsASession(t *testing.T) {
	t.Parallel()
	d := testDeps()
	hub, feed := NewLive(d)
	feed.flush(t.Context())
	d.Live, d.SessionsChanged = hub, hub.CheckSessions
	server := httptest.NewServer(NewHandler(d))
	defer server.Close()
	defer hub.Close()

	ask := func(token, channel string) string {
		t.Helper()
		header := http.Header{}
		if token != "" {
			header.Set("Cookie", sessionCookie+"="+token)
		}
		conn, _, err := websocket.Dial(t.Context(), server.URL+"/ws", &websocket.DialOptions{HTTPHeader: header})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.CloseNow() }()
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"op":"subscribe","channel":"`+channel+`"}`)); err != nil {
			t.Fatal(err)
		}
		_, data, err := conn.Read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, tt := range []struct{ token, channel, want string }{
		{"good-token", "account", `"subscribed"`},
		{"", "account", "not_logged_in"},
		{"expired", "account", "not_logged_in"},
		{"", "book:BTC", `"subscribed"`},
		{"", "book:DOGE", "unknown_channel"},
	} {
		if got := ask(tt.token, tt.channel); !strings.Contains(got, tt.want) {
			t.Errorf("%q asks for %s: got %s, want %s", tt.token, tt.channel, got, tt.want)
		}
	}
	if resp, err := http.Get(server.URL + "/healthz"); err != nil || resp.StatusCode != 200 {
		t.Errorf("the other routes are gone: %v", err)
	} else {
		_ = resp.Body.Close()
	}
}
