package ws

import "encoding/json"

// request is what a client sends.
type request struct {
	Op      string `json:"op"` // subscribe or unsubscribe
	Channel string `json:"channel"`
}

// message is what we send. Type is data, subscribed, unsubscribed, heartbeat,
// or error.
type message struct {
	Type    string          `json:"type"`
	Channel string          `json:"channel,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Code    string          `json:"code,omitempty"`
	Message string          `json:"message,omitempty"`
}

func (m message) encode() []byte {
	data, err := json.Marshal(m)
	if err != nil {
		panic(err) // Only possible when Data isn't JSON, which is our mistake.
	}
	return data
}

func problem(code, text string) []byte {
	return message{Type: "error", Code: code, Message: text}.encode()
}

var heartbeat = message{Type: "heartbeat"}.encode()
