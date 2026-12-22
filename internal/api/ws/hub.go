// Package ws sends live messages to browsers through WebSocket connections.
//
// Clients subscribe to channels. The hub knows who is in which channel. Every
// client has two goroutines, one that reads and one that writes, and a queue
// between the hub and the writer. Publishing only puts messages into queues, so
// it never waits for a slow connection.
package ws

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	maxClients      = 2000
	maxPerAddress   = 20
	maxChannels     = 20 // per client
	maxMessageBytes = 1024
	// queueSize is how many messages may wait for one client.
	queueSize      = 128
	writeTimeout   = 10 * time.Second
	heartbeatEvery = 5 * time.Second
	sessionsEvery  = time.Minute

	accountChannel = "account"
)

// StatusSessionEnded is the close code for a user who is no longer logged in.
const StatusSessionEnded websocket.StatusCode = 4001

// ErrNoSession means that a session token isn't valid.
var ErrNoSession = errors.New("no such session")

// Config holds what the hub needs from the rest of the API.
type Config struct {
	Log     *slog.Logger
	Metrics prometheus.Registerer
	// Origin is the address of our website. Pages of other sites are refused.
	Origin string
	// Public reports whether anyone may subscribe to a channel.
	Public func(channel string) bool
	// Token returns the session token of a request, and User its owner.
	Token func(*http.Request) string
	User  func(ctx context.Context, token string) (userID string, err error)
	// Address returns the visitor's address.
	Address func(*http.Request) string
	// OnAccount is called when a user starts to watch their account.
	OnAccount func(userID string)
}

// Hub connects publishers with clients.
type Hub struct {
	config Config
	host   string
	slow   prometheus.Counter

	// running counts the connections that are still open.
	running sync.WaitGroup

	mu        sync.Mutex // protects everything below
	closed    bool
	clients   map[*client]struct{}
	addresses map[string]int
	channels  map[string]map[*client]struct{}
	// states holds the last message of the channels that describe a state.
	states map[string][]byte
}

// New returns a hub without clients.
func New(c Config) *Hub {
	origin, err := url.Parse(c.Origin)
	if err != nil {
		panic(err) // main has already checked this setting.
	}
	h := &Hub{
		config: c, host: origin.Host, clients: map[*client]struct{}{}, addresses: map[string]int{},
		channels: map[string]map[*client]struct{}{}, states: map[string][]byte{},
		slow: prometheus.NewCounter(prometheus.CounterOpts{Name: "ws_slow_clients_total", Help: "Clients disconnected because they read too slowly."}),
	}
	c.Metrics.MustRegister(h.slow, prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "ws_clients", Help: "Connected WebSocket clients.",
	}, func() float64 { return float64(h.clientCount()) }))
	return h
}

func (h *Hub) clientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Run checks now and then whether the sessions of connected users still exist.
func (h *Hub) Run(ctx context.Context) error {
	ticker := time.NewTicker(sessionsEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			h.CheckSessions(ctx)
		}
	}
}

// ServeHTTP turns a request into a connection and serves it until it ends.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := &client{hub: h, token: h.config.Token(r), address: h.config.Address(r), queue: make(chan []byte, queueSize), goodbye: make(chan goodbye, 1)}
	if c.token != "" {
		user, err := h.config.User(r.Context(), c.token)
		if err != nil && !errors.Is(err, ErrNoSession) {
			h.config.Log.WarnContext(r.Context(), "couldn't check a session", "error", err)
			http.Error(w, "try again later", http.StatusServiceUnavailable)
			return
		}
		c.user = user
	}
	if status := h.enter(c); status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer h.leave(c)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{h.host}})
	if err != nil {
		return // Accept has already answered.
	}
	c.serve(r.Context(), conn)
}

func (h *Hub) enter(c *client) (status int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case h.closed || len(h.clients) >= maxClients:
		return http.StatusServiceUnavailable
	case h.addresses[c.address] >= maxPerAddress:
		return http.StatusTooManyRequests
	}
	h.clients[c] = struct{}{}
	h.addresses[c.address]++
	h.running.Add(1)
	return http.StatusOK
}

func (h *Hub) leave(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range c.channels {
		h.remove(c, name)
	}
	delete(h.clients, c)
	if h.addresses[c.address]--; h.addresses[c.address] == 0 {
		delete(h.addresses, c.address)
	}
	h.running.Done()
}

func (h *Hub) remove(c *client, name string) {
	delete(h.channels[name], c)
	if len(h.channels[name]) == 0 {
		delete(h.channels, name)
	}
}

// Publish sends a value to everyone in a channel.
func (h *Hub) Publish(channel string, value any) { h.publish(channel, channel, value, false) }

// PublishState is for channels that describe how something is now. New
// subscribers get the last value at once, and equal values are sent only once.
func (h *Hub) PublishState(channel string, value any) { h.publish(channel, channel, value, true) }

// PublishAccount sends a value to one user.
func (h *Hub) PublishAccount(userID string, value any) {
	h.publish(accountName(userID), accountChannel, value, false)
}

// accountName is the internal name of a user's own channel. Clients call it
// "account", so they can't even ask for that of another user.
func accountName(userID string) string { return accountChannel + ":" + userID }

func (h *Hub) publish(name, public string, value any, state bool) {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err) // All values are our own types.
	}
	text := message{Type: "data", Channel: public, Data: data}.encode()

	h.mu.Lock()
	defer h.mu.Unlock()
	if state {
		if bytes.Equal(h.states[name], text) {
			return
		}
		h.states[name] = text
	}
	for c := range h.channels[name] {
		h.enqueue(c, text)
	}
}

// enqueue never waits. A client whose queue is full can't keep up, and has to
// connect again and start from the current state.
func (h *Hub) enqueue(c *client, text []byte) {
	select {
	case c.queue <- text:
	default:
		if c.stop() {
			h.slow.Inc()
		}
	}
}

// Watching reports whether a user is watching their account now.
func (h *Hub) Watching(userID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.channels[accountName(userID)]) > 0
}

// CheckSessions disconnects users whose session has ended.
func (h *Hub) CheckSessions(ctx context.Context) {
	h.mu.Lock()
	var private []*client
	for c := range h.clients {
		if c.user != "" {
			private = append(private, c)
		}
	}
	h.mu.Unlock()

	// Redis is slow compared to a lock, so we ask without holding it.
	for _, c := range private {
		if _, err := h.config.User(ctx, c.token); errors.Is(err, ErrNoSession) {
			c.end(StatusSessionEnded, "session ended")
		}
	}
}

// Close disconnects everyone and waits until they are gone.
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	for c := range h.clients {
		c.end(websocket.StatusGoingAway, "restarting")
	}
	h.mu.Unlock()
	h.running.Wait()
}
