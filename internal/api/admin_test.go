package api

import (
	"context"
	"errors"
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
	quiet   bool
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

func (f fakeAdmin) Running(context.Context) (*exchangev1.GetStatusResponse, error) {
	if f.quiet {
		return &exchangev1.GetStatusResponse{}, f.err
	}
	return &exchangev1.GetStatusResponse{Scenario: "crash", ElapsedSeconds: 5, TotalSeconds: 60, BotRequests: map[string]int64{"maker": 7}}, f.err
}

func TestAdmin_NobodyElseGetsIn(t *testing.T) {
	t.Parallel()
	for token, want := range map[string]int{"": 401, "expired": 401, "good-token": 403, "unverified": 403, "admin": 200} {
		if resp := send("GET", "/api/v1/admin/status", "", withSession(token)); resp.Code != want {
			t.Errorf("%q asks for the status: got %d, want %d", token, resp.Code, want)
		}
	}
}

func TestScenarios_EveryVerifiedUserCanStartOne(t *testing.T) {
	t.Parallel()
	for token, want := range map[string]int{"": 401, "expired": 401, "unverified": 403, "good-token": 202, "admin": 202} {
		var started []string
		d := testDeps()
		d.Admin = fakeAdmin{started: &started}
		resp := sendTo(d, "POST", "/api/v1/scenarios", `{"scenario":"crash"}`, withSession(token))
		if resp.Code != want {
			t.Errorf("%q starts a crash: got %d, want %d", token, resp.Code, want)
		}
		if (want == 202) != (len(started) == 1 && strings.HasSuffix(started[0], " crash")) {
			t.Errorf("%q: started %v", token, started)
		}
	}
}

func TestScenarios_ShowWhatIsRunning(t *testing.T) {
	t.Parallel()
	for quiet, want := range map[bool]string{true: `{"running":null}`, false: `{"running":{"scenario":"crash","elapsed_seconds":5,"total_seconds":60}}`} {
		d := testDeps()
		d.Admin = fakeAdmin{quiet: quiet}
		resp := sendTo(d, "GET", "/api/v1/scenarios", "", withSession("good-token"))
		// Bots and names of others are only for admins.
		if got := strings.TrimSpace(resp.Body.String()); resp.Code != 200 || got != want {
			t.Errorf("got  %d %s\nwant %s", resp.Code, got, want)
		}
	}
	d := testDeps()
	d.Admin = fakeAdmin{err: admin.ErrUnavailable}
	if resp := sendTo(d, "GET", "/api/v1/scenarios", "", withSession("good-token")); resp.Code != 503 {
		t.Errorf("without a simulator: got %d", resp.Code)
	}
}

func TestAdmin_Status(t *testing.T) {
	t.Parallel()
	resp := sendTo(testDeps(), "GET", "/api/v1/admin/status", "", withSession("admin"))
	want := `{"running":{"scenario":"crash","elapsed_seconds":5,"total_seconds":60},"bot_requests":{"maker":7,"noise":0},` +
		`"actions":[{"id":1,"user_id":"` + ana.String() + `","action":"crash","created_at":"2026-01-02T12:00:00Z"}]}`
	if got := strings.TrimSpace(resp.Body.String()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAdmin_ExplainsErrors(t *testing.T) {
	t.Parallel()
	for want, err := range map[int]error{409: admin.ErrRunning, 422: admin.ErrScenario, 503: admin.ErrUnavailable, 500: errors.New("secret detail")} {
		d := testDeps()
		d.Admin = fakeAdmin{err: err}
		resp := sendTo(d, "POST", "/api/v1/scenarios", `{"scenario":"x"}`, withSession("admin"))
		if resp.Code != want || strings.Contains(resp.Body.String(), "secret") {
			t.Errorf("%v: got %d %s, want %d", err, resp.Code, resp.Body, want)
		}
	}
}

func TestScenarios_SayWhenThePriceIsTooFar(t *testing.T) {
	t.Parallel()
	d := testDeps()
	d.Admin = fakeAdmin{err: admin.ErrTooFar}
	resp := sendTo(d, "POST", "/api/v1/scenarios", `{"scenario":"pump"}`, withSession("good-token"))
	if resp.Code != 409 || !strings.Contains(resp.Body.String(), "price_too_far") {
		t.Errorf("got %d %s", resp.Code, resp.Body)
	}
}
