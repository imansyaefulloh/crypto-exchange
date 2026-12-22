package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"crypto-exchange/internal/admin"
)

type adminService interface {
	StartScenario(ctx context.Context, adminID uuid.UUID, scenario string) error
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
	h.log.InfoContext(r.Context(), "scenario started", "scenario", body.Scenario, "admin_id", user.ID)
	writeJSON(w, http.StatusAccepted, statusBody{"started"})
}

type runningBody struct {
	Scenario string `json:"scenario"`
	Elapsed  int32  `json:"elapsed_seconds"`
	Total    int32  `json:"total_seconds"`
}

type adminActionBody struct {
	ID        int64     `json:"id"`
	AdminID   string    `json:"admin_id"`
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
	}{BotRequests: map[string]int64{"maker": 0, "noise": 0}, Actions: make([]adminActionBody, 0, len(s.Actions))}
	if name := s.Simulator.GetScenario(); name != "" {
		body.Running = &runningBody{name, s.Simulator.GetElapsedSeconds(), s.Simulator.GetTotalSeconds()}
	}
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
	case errors.Is(err, admin.ErrScenario):
		writeError(w, r, http.StatusUnprocessableEntity, "unknown_scenario", "The scenario must be crash, pump, or calm.")
	case errors.Is(err, admin.ErrUnavailable):
		h.log.ErrorContext(r.Context(), "simulator unavailable", "error", err)
		writeUnavailable(w, r)
	default:
		writeInternalError(w, r, h.log, err)
	}
}
