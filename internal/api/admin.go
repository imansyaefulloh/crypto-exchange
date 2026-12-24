package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/admin"
)

type adminService interface {
	StartScenario(ctx context.Context, userID uuid.UUID, scenario string) error
	Running(ctx context.Context) (*exchangev1.GetStatusResponse, error)
	Status(ctx context.Context) (admin.Status, error)
}

type adminHandlers struct {
	log   *slog.Logger
	admin adminService
}

// requireAdmin lets only admins through. It must come after requireUser.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user := currentUser(r.Context()); !user.Admin || !user.Verified {
			writeError(w, r, http.StatusForbidden, "not_an_admin", "Only admins can do this.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h adminHandlers) startScenario(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scenario string `json:"scenario"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	user := currentUser(r.Context())
	if err := h.admin.StartScenario(r.Context(), user.ID, body.Scenario); err != nil {
		h.fail(w, r, err)
		return
	}
	h.log.InfoContext(r.Context(), "scenario started", "scenario", body.Scenario, "user_id", user.ID)
	writeJSON(w, http.StatusAccepted, statusBody{"started"})
}

type runningBody struct {
	Scenario string `json:"scenario"`
	Elapsed  int32  `json:"elapsed_seconds"`
	Total    int32  `json:"total_seconds"`
}

// runningScenario returns nil when nothing special is happening.
func runningScenario(s *exchangev1.GetStatusResponse) *runningBody {
	if s.GetScenario() == "" {
		return nil
	}
	return &runningBody{s.GetScenario(), s.GetElapsedSeconds(), s.GetTotalSeconds()}
}

// running tells every user what is happening, but not who started it.
func (h adminHandlers) running(w http.ResponseWriter, r *http.Request) {
	s, err := h.admin.Running(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Running *runningBody `json:"running"`
	}{runningScenario(s)})
}

type adminActionBody struct {
	ID        int64     `json:"id"`
	UserID    string    `json:"user_id"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

func (h adminHandlers) status(w http.ResponseWriter, r *http.Request) {
	s, err := h.admin.Status(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body := struct {
		Running     *runningBody      `json:"running"` // null when nothing special is happening
		BotRequests map[string]int64  `json:"bot_requests"`
		Actions     []adminActionBody `json:"actions"`
	}{Running: runningScenario(s.Simulator), BotRequests: map[string]int64{"maker": 0, "noise": 0}, Actions: make([]adminActionBody, 0, len(s.Actions))}
	for bot, n := range s.Simulator.GetBotRequests() {
		body.BotRequests[bot] = n
	}
	for _, a := range s.Actions {
		body.Actions = append(body.Actions, adminActionBody{a.ID, a.AdminID.String(), a.Action, a.CreatedAt})
	}
	writeJSON(w, http.StatusOK, body)
}

func (h adminHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, admin.ErrRunning):
		writeError(w, r, http.StatusConflict, "scenario_running", "Another scenario is still running. Wait until it has ended.")
	case errors.Is(err, admin.ErrTooFar):
		writeError(w, r, http.StatusConflict, "price_too_far", "The price is already far from normal. Move it the other way, or wait until it returns.")
	case errors.Is(err, admin.ErrScenario):
		writeError(w, r, http.StatusUnprocessableEntity, "unknown_scenario", "The scenario must be crash, pump, or calm.")
	case errors.Is(err, admin.ErrUnavailable):
		writeUnavailable(w, r, h.log, "simulator", err)
	default:
		writeInternalError(w, r, h.log, err)
	}
}
