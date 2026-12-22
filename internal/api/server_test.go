package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestHealthz_ReturnsOKAsJSON(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	NewHandler(databaseUp).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	// A cached answer could hide a server that has stopped working.
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body, err)
	}
	if body["status"] != "ok" {
		t.Errorf("status field = %q, want ok", body["status"])
	}
}

func databaseUp(context.Context) error { return nil }

func TestHealthz_IgnoresTheDatabase(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	databaseDown := func(context.Context) error { return errors.New("down") }

	NewHandler(databaseDown).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadyz_ReportsWhetherTheDatabaseAnswers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		ping     func(context.Context) error
		wantCode int
		wantBody string
	}{
		{"database up", databaseUp, http.StatusOK, `{"status":"ok"}`},
		{
			"database down",
			func(context.Context) error { return errors.New("dial db-host:5432: refused") },
			http.StatusServiceUnavailable,
			// The cause belongs in the log, not in a public response.
			`{"status":"unavailable"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()

			NewHandler(tt.ping).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// A database that accepts connections but never answers must not make the
// readiness check hang as well.
func TestReadyz_LimitsHowLongItWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stuck := func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}
		rec := httptest.NewRecorder()
		start := time.Now()

		NewHandler(stuck).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if waited := time.Since(start); waited != readyTimeout {
			t.Errorf("waited %v, want %v", waited, readyTimeout)
		}
	})
}

func TestHandler_RejectsOtherRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, method, path string
		want               int
	}{
		{"wrong method", http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/nope", http.StatusNotFound},
		{"longer path", http.MethodGet, "/healthz/extra", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()

			NewHandler(databaseUp).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.want {
				t.Errorf("%s %s: status = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
			}
		})
	}
}

// slowServer runs Serve with a handler that waits until release is closed.
// It returns after one request is already inside that handler.
type slowServer struct {
	addr    string
	release chan struct{}
	stop    context.CancelFunc
	served  chan error // the result of Serve
	status  chan int   // the client's response status, or 0 if it got none
}

func startSlowServer(t *testing.T, timeout time.Duration) *slowServer {
	t.Helper()
	ln := listen(t)
	ctx, stop := context.WithCancel(t.Context())
	s := &slowServer{
		addr:    ln.Addr().String(),
		release: make(chan struct{}),
		stop:    stop,
		served:  make(chan error, 1),
		status:  make(chan int, 1),
	}
	entered := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-s.release
		w.WriteHeader(http.StatusOK)
	})
	go func() { s.served <- Serve(ctx, ln, handler, timeout) }()
	go func() {
		resp, err := http.Get("http://" + s.addr)
		if err != nil {
			s.status <- 0
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		s.status <- resp.StatusCode
	}()
	wait(t, entered, "the request to reach the handler")
	return s
}

func TestServe_FinishesActiveRequestsBeforeStopping(t *testing.T) {
	t.Parallel()
	s := startSlowServer(t, 10*time.Second)

	s.stop()
	waitUntilRefused(t, s.addr)
	select {
	case err := <-s.served:
		t.Fatalf("Serve returned %v while a request was still active", err)
	default:
	}
	close(s.release)

	if got := wait(t, s.status, "the response"); got != http.StatusOK {
		t.Errorf("active request: status = %d, want %d", got, http.StatusOK)
	}
	if err := wait(t, s.served, "Serve to return"); err != nil {
		t.Errorf("Serve() error = %v, want nil after a clean stop", err)
	}
}

func TestServe_GivesUpOnStuckRequests(t *testing.T) {
	t.Parallel()
	s := startSlowServer(t, 20*time.Millisecond)
	defer close(s.release)

	s.stop()

	if err := wait(t, s.served, "Serve to return"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Serve() error = %v, want context.DeadlineExceeded", err)
	}
	if got := wait(t, s.status, "the stuck connection to close"); got != 0 {
		t.Errorf("stuck request: status = %d, want its connection closed", got)
	}
}

func TestServe_ReportsListenerFailure(t *testing.T) {
	t.Parallel()
	ln := listen(t)
	_ = ln.Close()
	served := make(chan error, 1)

	go func() { served <- Serve(t.Context(), ln, NewHandler(databaseUp), time.Second) }()

	if err := wait(t, served, "Serve to return"); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Serve() error = %v, want net.ErrClosed", err)
	}
}

// listen opens a free local port, so tests can run at the same time.
func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

// wait receives one value, or fails the test instead of hanging forever.
func wait[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

// waitUntilRefused returns once the server accepts no new connections.
func waitUntilRefused(t *testing.T, addr string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return
		}
		_ = conn.Close()
		time.Sleep(time.Millisecond)
	}
	t.Fatal("server still accepts connections after being told to stop")
}
