// Package loadtest sends many orders to a running exchange. It measures how long
// they take, and checks that none is lost or repeated.
package loadtest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
	"uuid"

	"golang.org/x/sync/errgroup"

	"crypto-exchange/internal/fixed"
)

const (
	symbol   = "BTCUSDT-PERP"
	quantity = "0.001"
	// giveUpAfter is how long one order is tried again. A killed service needs
	// a few seconds to come back.
	giveUpAfter = 30 * time.Second
)

// Config describes a load test.
type Config struct {
	URL      string
	Rate     int // orders per second, from all users together
	Duration time.Duration
	// Accounts are the users who trade. Without any, the test registers Users
	// new ones, and reads their emails from the Mailpit at MailURL.
	Accounts []Account
	Users    int
	MailURL  string
	// Settle is how long to wait for the last results.
	Settle time.Duration
}

// trader is one user during the test.
type trader struct {
	*client
	mu       sync.Mutex
	started  map[string]time.Time // accepted orders and their planned start
	finished map[string]time.Time // live results. They can arrive before the answer.
	failed   int                  // orders that we don't know anything about
}

// Run sends the orders and returns what happened to them.
func Run(ctx context.Context, cfg Config) (*Report, error) {
	traders, err := logInAll(ctx, cfg)
	if err != nil {
		return nil, err
	}
	liveCtx, stop := context.WithCancel(ctx)
	defer stop()
	ready := make(chan struct{}, len(traders))
	for _, t := range traders {
		go t.listen(liveCtx, sync.OnceFunc(func() { ready <- struct{}{} }), func(id string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.finished[id].IsZero() {
				t.finished[id] = time.Now()
			}
		})
	}
	if err := waitForLive(ctx, traders, ready, cfg.Settle); err != nil {
		return nil, err
	}

	report := &Report{Refused: map[string]int{}}
	begin := time.Now().Add(-time.Second) // The clock of the server can be a little behind.
	sendAll(ctx, cfg, traders, report)
	for end := time.Now().Add(cfg.Settle); time.Now().Before(end) && ctx.Err() == nil && waiting(traders) > 0; {
		time.Sleep(50 * time.Millisecond)
	}
	for _, t := range traders {
		if err := t.compare(ctx, begin, cfg.Settle, report); err != nil {
			return report, fmt.Errorf("read the history: %w", err)
		}
	}
	return report, nil
}

// waitForLive waits until every trader sees live results. The exchange can refuse
// a connection for as long as we ask, so waiting without a limit could take forever.
func waitForLive(ctx context.Context, traders []*trader, ready <-chan struct{}, patience time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	for n := range traders {
		select {
		case <-ready:
		case <-ctx.Done():
			var reasons []error
			for _, t := range traders {
				if err := t.refusal.Load(); err != nil {
					reasons = append(reasons, *err)
					break // The others usually have the same reason.
				}
			}
			return fmt.Errorf("only %d of %d users have a live connection: %w", n, len(traders), errors.Join(append(reasons, ctx.Err())...))
		}
	}
	return nil
}

func logInAll(ctx context.Context, cfg Config) ([]*trader, error) {
	// By default, Go keeps only two open connections to a server.
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // documented
	transport.MaxIdleConnsPerHost = 200
	web := &http.Client{Transport: transport, Timeout: 10 * time.Second}

	traders := make([]*trader, max(len(cfg.Accounts), cfg.Users))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4) // Checking a password is slow on purpose.
	for i := range traders {
		t := &trader{client: &client{http: web, url: cfg.URL}, started: map[string]time.Time{}, finished: map[string]time.Time{}}
		traders[i] = t
		group.Go(func() (err error) {
			var account Account
			if len(cfg.Accounts) > 0 {
				account = cfg.Accounts[i]
			} else if account, err = t.register(ctx, cfg.MailURL); err != nil {
				return err
			}
			return t.logIn(ctx, account)
		})
	}
	return traders, group.Wait()
}

// sendAll starts orders at a steady pace, and doesn't wait for slow ones. Users
// don't wait for each other either. If we did, a pause of the exchange would
// also pause the test, and the report would look much too good.
func sendAll(ctx context.Context, cfg Config, traders []*trader, report *Report) {
	var mu sync.Mutex // guards the report
	var sending sync.WaitGroup
	start, gap := time.Now(), time.Second/time.Duration(cfg.Rate)
	for i := range int(cfg.Duration / gap) {
		planned := start.Add(time.Duration(i) * gap)
		select {
		case <-ctx.Done():
			sending.Wait()
			return
		case <-time.After(time.Until(planned)):
		}
		t := traders[i%len(traders)]
		// Everyone buys and sells in turns, so that positions stay small.
		side := []string{"buy", "sell"}[i/len(traders)%2]
		sending.Go(func() {
			retries, err := t.send(ctx, side, planned)
			took := time.Since(planned)
			mu.Lock()
			defer mu.Unlock()
			report.Sent++
			report.Retries += retries
			var refused apiError
			switch {
			case err == nil:
				report.Accepted++
				report.Responses = append(report.Responses, took)
			case errors.As(err, &refused):
				report.Refused[refused.Code]++
			default:
				report.Refused["no answer"]++
			}
		})
	}
	sending.Wait()
}

// send places one order. After a failure we can't know whether the exchange got
// it, so we ask again with the same key, which can't create a second order.
func (t *trader) send(ctx context.Context, side string, planned time.Time) (retries int, err error) {
	key := uuid.New().String()
	in := map[string]string{"symbol": symbol, "side": side, "type": "market", "quantity": quantity}
	for ; ; retries++ {
		var out struct {
			ID string `json:"id"`
		}
		err = t.call(ctx, http.MethodPost, "/api/v1/orders", key, in, &out)
		if err == nil {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.started[out.ID] = planned
			return retries, nil
		}
		var refused apiError
		if errors.As(err, &refused) && refused.Status < 500 {
			return retries, err
		}
		if ctx.Err() != nil || time.Since(planned) > giveUpAfter {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.failed++
			return retries, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// waiting returns the number of accepted orders without a live result.
func waiting(traders []*trader) (n int) {
	for _, t := range traders {
		t.mu.Lock()
		for id := range t.started {
			if t.finished[id].IsZero() {
				n++
			}
		}
		t.mu.Unlock()
	}
	return n
}

// compare looks for every order in the history, which is what counts in the end.
func (t *trader) compare(ctx context.Context, begin time.Time, patience time.Duration, report *Report) error {
	var orders map[string]order
	var listed int
	// The history can be a little behind, and much more after a crash.
	for end := time.Now().Add(patience); ; {
		list, err := history(ctx, t.client, "/api/v1/orders", begin, func(o order) time.Time { return o.CreatedAt })
		if err != nil {
			return err
		}
		orders, listed = map[string]order{}, len(list)
		for _, o := range list {
			orders[o.ID] = o
		}
		if t.unsaved(orders) == 0 || time.Now().After(end) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	fills, err := history(ctx, t.client, "/api/v1/fills", begin, func(f fill) time.Time { return f.CreatedAt })
	if err != nil {
		return err
	}
	filled := map[string]int64{}
	for _, f := range fills {
		filled[f.OrderID] += units(f.Quantity)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	lost := t.unsaved(orders)
	report.Lost += lost
	report.Saved += len(t.started) - lost
	// Orders without an answer may be in the history. Any other extra is wrong.
	report.Repeated += max(0, listed-len(t.started)-t.failed)
	for id, o := range orders {
		if units(o.Filled) != filled[id] {
			report.WrongFills++
		}
	}
	for id, planned := range t.started {
		if at := t.finished[id]; at.IsZero() {
			report.NoLiveResult++
		} else {
			report.Results = append(report.Results, at.Sub(planned))
		}
	}
	return nil
}

func (t *trader) unsaved(orders map[string]order) (n int) {
	for id := range t.started {
		if !orders[id].final() {
			n++
		}
	}
	return n
}

// units turns a decimal into a whole number that can be compared exactly.
func units(text string) int64 {
	n, err := fixed.Parse(text, 8)
	if err != nil {
		return -1
	}
	return n
}
