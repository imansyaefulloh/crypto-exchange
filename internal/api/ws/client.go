package ws

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// client is one connection.
type client struct {
	hub     *Hub
	token   string
	user    string // empty for visitors
	address string
	// queue holds messages that are ready to be sent.
	queue chan []byte
	// goodbye asks the writer to end the connection politely.
	goodbye chan goodbye
	// cancel ends it at once. It is nil until the connection exists.
	cancel atomic.Pointer[context.CancelFunc]

	channels []string // protected by hub.mu
}

type goodbye struct {
	code   websocket.StatusCode
	reason string
}

// serve reads and writes until the connection ends.
func (c *client) serve(ctx context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	c.cancel.Store(&cancel)
	written := make(chan struct{})
	go func() {
		defer close(written)
		defer cancel() // Without a writer, reading makes no sense.
		c.write(ctx, conn)
	}()
	conn.SetReadLimit(maxMessageBytes)
	c.read(ctx, conn)
	cancel()
	<-written
	_ = conn.CloseNow()
}

func (c *client) write(ctx context.Context, conn *websocket.Conn) {
	// Browsers can't see WebSocket pings. A normal message tells the page that
	// it is still connected, even when nothing happens in the market.
	beat := time.NewTicker(heartbeatEvery)
	defer beat.Stop()
	for {
		var text []byte
		select {
		case <-ctx.Done():
			return
		case g := <-c.goodbye:
			_ = conn.Close(g.code, g.reason)
			return
		case <-beat.C:
			text = heartbeat
		case text = <-c.queue:
		}
		writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
		err := conn.Write(writeCtx, websocket.MessageText, text)
		cancel()
		if err != nil {
			return
		}
	}
}

func (c *client) read(ctx context.Context, conn *websocket.Conn) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		c.hub.handle(c, data)
	}
}

// end closes the connection with a reason. Only the first reason counts.
func (c *client) end(code websocket.StatusCode, reason string) {
	select {
	case c.goodbye <- goodbye{code, reason}:
	default:
	}
}

// stop closes the connection at once. A polite goodbye would have to wait
// behind everything that the client hasn't read yet. It returns false when the
// connection was already stopped.
func (c *client) stop() bool {
	cancel := c.cancel.Swap(nil)
	if cancel == nil {
		return false
	}
	(*cancel)()
	return true
}

// handle carries out one message of a client.
func (h *Hub) handle(c *client, data []byte) {
	var r request
	err := json.Unmarshal(data, &r)

	h.mu.Lock()
	watches := false
	switch {
	case err != nil || r.Op != "subscribe" && r.Op != "unsubscribe":
		h.enqueue(c, problem("invalid_message", `Send {"op":"subscribe","channel":"..."} or "unsubscribe".`))
	case r.Op == "unsubscribe":
		h.unsubscribe(c, r.Channel)
	default:
		watches = h.subscribe(c, r.Channel)
	}
	h.mu.Unlock()
	// Our caller may publish right away, which needs the lock.
	if watches && h.config.OnAccount != nil {
		h.config.OnAccount(c.user)
	}
}

// subscribe adds a client to a channel. It returns true when a user starts to
// watch their account.
func (h *Hub) subscribe(c *client, channel string) (watches bool) {
	name := channel
	switch {
	case channel == accountChannel && c.user == "":
		h.enqueue(c, problem("not_logged_in", "Log in to see your account."))
		return false
	case channel == accountChannel:
		name = accountName(c.user)
	case !h.config.Public(channel):
		h.enqueue(c, problem("unknown_channel", "There is no such channel."))
		return false
	}
	if !slices.Contains(c.channels, name) {
		if len(c.channels) >= maxChannels {
			h.enqueue(c, problem("too_many_channels", "Unsubscribe from another channel first."))
			return false
		}
		c.channels = append(c.channels, name)
		if h.channels[name] == nil {
			h.channels[name] = map[*client]struct{}{}
		}
		h.channels[name][c] = struct{}{}
	}
	h.enqueue(c, message{Type: "subscribed", Channel: channel}.encode())
	if state := h.states[name]; state != nil {
		h.enqueue(c, state)
	}
	return channel == accountChannel
}

func (h *Hub) unsubscribe(c *client, channel string) {
	name := channel
	if channel == accountChannel {
		name = accountName(c.user)
	}
	if i := slices.Index(c.channels, name); i >= 0 {
		c.channels = slices.Delete(c.channels, i, i+1)
		h.remove(c, name)
	}
	h.enqueue(c, message{Type: "unsubscribed", Channel: channel}.encode())
}
