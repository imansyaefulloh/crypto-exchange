package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"crypto-exchange/gen/db"
	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/admin"
)

type fakeAdmin struct {
	err     error
	started *[]string
}

func (f fakeAdmin) StartScenario(_ context.Context, id uuid.UUID, scenario string) error {
	if f.started != nil {
		*f.started = append(*f.started, id.String()+" "+scenario)
	}
	return f.err
}

func (f fakeAdmin) Status(context.Context) (admin.Status, error) {
	return admin.Status{
		Simulator: &exchangev1.GetStatusResponse{Scenario: "crash", ElapsedSeconds: 5, TotalSeconds: 60, BotRequests: map[string]int64{"maker": 7}},
		Actions:   []db.AdminAction{{ID: 1, AdminID: ana, Action: "crash", CreatedAt: noon}},
	}, f.err
}

func TestAdmin_NobodyElseGetsIn(t *testing.T) {
	t.Parallel()
	for token, want := range map[string]int{"": 401, "expired": 401, "good-token": 403, "unverified": 403, "admin": 202} {
		var started []string
		d := testDeps()
		d.Admin = fakeAdmin{started: &started}
		resp := sendTo(d, "POST", "/api/v1/admin/scenarios", `{"scenario":"crash"}`, withSession(token))
		if resp.Code != want {
			t.Errorf("%q starts a crash: got %d, want %d", token, resp.Code, want)
		}
		if wantCalls := fmt.Sprint([]string{ana.String() + " crash"}); (want == 202) != (fmt.Sprint(started) == wantCalls) {
			t.Errorf("%q: started %v", token, started)
		}
		if want == 202 {
			want = 200
		}
		if resp := sendTo(d, "GET", "/api/v1/admin/status", "", withSession(token)); resp.Code != want {
			t.Errorf("%q asks for the status: got %d, want %d", token, resp.Code, want)
		}
	}
}

func TestAdmin_Status(t *testing.T) {
	t.Parallel()
	resp := sendTo(testDeps(), "GET", "/api/v1/admin/status", "", withSession("admin"))
	want := `{"running":{"scenario":"crash","elapsed_seconds":5,"total_seconds":60},"bot_requests":{"maker":7,"noise":0},` +
		`"actions":[{"id":1,"admin_id":"` + ana.String() + `","action":"crash","created_at":"2026-01-02T12:00:00Z"}]}`
	if got := strings.TrimSpace(resp.Body.String()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAdmin_ExplainsErrors(t *testing.T) {
	t.Parallel()
	for want, err := range map[int]error{409: admin.ErrRunning, 422: admin.ErrScenario, 503: admin.ErrUnavailable, 500: errors.New("secret detail")} {
		d := testDeps()
		d.Admin = fakeAdmin{err: err}
		resp := sendTo(d, "POST", "/api/v1/admin/scenarios", `{"scenario":"x"}`, withSession("admin"))
		if resp.Code != want || strings.Contains(resp.Body.String(), "secret") {
			t.Errorf("%v: got %d %s, want %d", err, resp.Code, resp.Body, want)
		}
	}
}
