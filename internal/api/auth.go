package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"crypto-exchange/internal/identity"
)

// identityService lists what the handlers need from the identity package.
// Defining it here, where it is used, lets tests supply a small fake.
type identityService interface {
	Register(ctx context.Context, email, password string) error
	VerifyEmail(ctx context.Context, token string) error
	ResendVerification(ctx context.Context, email string) error
}

type authHandlers struct {
	log      *slog.Logger
	identity identityService
}

func (h authHandlers) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.identity.Register(r.Context(), body.Email, body.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"check_email"})
}

func (h authHandlers) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.identity.VerifyEmail(r.Context(), body.Token); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusBody{"verified"})
}

func (h authHandlers) resendVerification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.identity.ResendVerification(r.Context(), body.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"check_email"})
}

// fail turns an identity error into a response. Unknown errors are our fault:
// their details go to the log and never to the client.
func (h authHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrInvalidEmail):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_email", "Enter a valid email address.")
	case errors.Is(err, identity.ErrPasswordLength):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_password", "Use a password of 10 to 128 characters.")
	case errors.Is(err, identity.ErrInvalidToken):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_link", "This link is no longer valid. Request a new one.")
	default:
		writeInternalError(w, r, h.log, err)
	}
}
