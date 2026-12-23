package loadtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/coder/websocket"
)

// ErrRemoteTarget means that the address belongs to another computer.
var ErrRemoteTarget = errors.New("this isn't your own computer, and a load test can disturb its users: add -allow-remote only for a system you own")

// CheckTarget refuses other computers, unless the caller allows them.
func CheckTarget(target string, allowRemote bool) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		return fmt.Errorf("%q isn't the address of a website", target)
	}
	ip := net.ParseIP(u.Hostname())
	if local := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback(); !local && !allowRemote {
		return fmt.Errorf("%s: %w", u.Hostname(), ErrRemoteTarget)
	}
	return nil
}

// Account is a user of the exchange.
type Account struct{ Email, Password string }

// client talks to the API as one user.
type client struct {
	http    *http.Client
	url     string
	cookies []*http.Cookie
	// refusal is why the last try to open a live connection failed.
	refusal atomic.Pointer[error]
}

// apiError is any answer that isn't a success.
type apiError struct {
	Status int
	Code   string
}

func (e apiError) Error() string { return fmt.Sprintf("the API answered %d %s", e.Status, e.Code) }

// call sends one request and decodes the answer into out, which may be nil.
func (c *client) call(ctx context.Context, method, path, key string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	// Go's cookie jar would refuse to send a secure cookie to http://localhost.
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var problem struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &problem) // Nginx answers with HTML instead.
		return apiError{resp.StatusCode, problem.Error.Code}
	}
	if cookies := resp.Cookies(); len(cookies) > 0 {
		c.cookies = cookies
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// logIn starts a session and makes sure that the user has money.
func (c *client) logIn(ctx context.Context, a Account) error {
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": a.Email, "password": a.Password}, nil); err != nil {
		return fmt.Errorf("log in: %w", err)
	}
	deposited := false
	return eventually(ctx, "the deposit", func() error {
		var account struct {
			Available string `json:"available"`
		}
		if err := c.call(ctx, http.MethodGet, "/api/v1/account", "", nil, &account); err != nil {
			return err
		}
		if units(account.Available) >= units("1000") {
			return nil
		}
		if !deposited {
			if err := c.call(ctx, http.MethodPost, "/api/v1/deposits", uuid.New().String(), map[string]string{"amount": "10000"}, nil); err != nil {
				return err
			}
			deposited = true
		}
		return errors.New("the money hasn't arrived yet")
	})
}

var tokenInLink = regexp.MustCompile(`#token=(\S+)`)

// register creates a user, and reads the email with the link from Mailpit.
func (c *client) register(ctx context.Context, mailURL string) (Account, error) {
	a := Account{"load-" + uuid.New().String() + "@example.com", uuid.New().String()}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/register", "", map[string]string{"email": a.Email, "password": a.Password}, nil); err != nil {
		return a, fmt.Errorf("register: %w", err)
	}
	mail := &client{http: c.http, url: mailURL}
	token := ""
	err := eventually(ctx, "the email", func() error {
		var found struct {
			Messages []struct{ ID string }
		}
		if err := mail.call(ctx, http.MethodGet, "/api/v1/search?query="+url.QueryEscape(`to:"`+a.Email+`"`), "", nil, &found); err != nil {
			return err
		}
		if len(found.Messages) == 0 {
			return errors.New("no email yet")
		}
		var message struct{ Text string }
		if err := mail.call(ctx, http.MethodGet, "/api/v1/message/"+found.Messages[0].ID, "", nil, &message); err != nil {
			return err
		}
		match := tokenInLink.FindStringSubmatch(message.Text)
		if match == nil {
			return errors.New("the email has no link")
		}
		token = match[1]
		return nil
	})
	if err != nil {
		return a, err
	}
	if err := c.call(ctx, http.MethodPost, "/api/v1/auth/email/verify", "", map[string]string{"token": token}, nil); err != nil {
		return a, fmt.Errorf("verify: %w", err)
	}
	return a, nil
}

// eventually repeats f until it succeeds, for up to 20 seconds.
func eventually(ctx context.Context, what string, f func() error) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		err := f()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for %s: %w", what, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

type order struct {
	ID        string    `json:"id"`
	Filled    string    `json:"filled"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func (o order) final() bool {
	return slices.Contains([]string{"filled", "cancelled", "rejected"}, o.Status)
}

type fill struct {
	OrderID   string    `json:"order_id"`
	Quantity  string    `json:"quantity"`
	CreatedAt time.Time `json:"created_at"`
}

// history reads all pages of a list, back to the start of the test.
func history[T any](ctx context.Context, c *client, path string, start time.Time, createdAt func(T) time.Time) ([]T, error) {
	var all []T
	query := ""
	for {
		var page struct {
			Items []T     `json:"items"`
			Next  *string `json:"next"`
		}
		if err := c.call(ctx, http.MethodGet, path+query, "", nil, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if createdAt(item).Before(start) {
				return all, nil
			}
			all = append(all, item)
		}
		if page.Next == nil {
			return all, nil
		}
		query = "?before=" + url.QueryEscape(*page.Next)
	}
}

// listen calls ready once, and then finished for every order that has reached
// its final status. It connects again when the connection breaks.
func (c *client) listen(ctx context.Context, ready func(), finished func(orderID string)) {
	for ctx.Err() == nil {
		_ = c.listenOnce(ctx, ready, finished)
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (c *client) listenOnce(ctx context.Context, ready func(), finished func(orderID string)) error {
	header := http.Header{}
	for _, cookie := range c.cookies {
		header.Add("Cookie", cookie.Name+"="+cookie.Value)
	}
	conn, _, err := websocket.Dial(ctx, c.url+"/ws", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		c.refusal.Store(&err)
		return err
	}
	c.refusal.Store(nil)
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(1 << 20)
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"op":"subscribe","channel":"account"}`)); err != nil {
		return err
	}
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var msg struct {
			Type string `json:"type"`
			Data struct {
				Order *order `json:"order"`
			} `json:"data"`
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			return err
		}
		if msg.Type == "subscribed" {
			ready()
		}
		if o := msg.Data.Order; o != nil && o.final() {
			finished(o.ID)
		}
	}
}
