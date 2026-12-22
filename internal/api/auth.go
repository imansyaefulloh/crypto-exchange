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
	Login(ctx context.Context, email, password string) (token string, err error)
	Logout(ctx context.Context, token string) error
	UserBySession(ctx context.Context, token string) (identity.User, error)
	VerifyEmail(ctx context.Context, token string) error
	ResendVerification(ctx context.Context, email string) error
	RequestPasswordReset(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token, password string) error
}

type authHandlers struct {
	log      *slog.Logger
	identity identityService
	limits   limits
	// sessionsChanged ends live connections that are no longer allowed.
	sessionsChanged func(context.Context)
}

func (h authHandlers) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !h.limits.checkIP(w, r, limitRegister) || !readJSON(w, r, &body) {
		return
	}
	if err := h.identity.Register(r.Context(), body.Email, body.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"check_email"})
}

func (h authHandlers) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !h.limits.checkIP(w, r, limitLoginIP) || !readJSON(w, r, &body) {
		return
	}
	if !h.limits.checkEmail(w, r, limitLoginEmail, body.Email) {
		return
	}
	token, err := h.identity.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, statusBody{"logged_in"})
}

func (h authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if token := sessionToken(r); token != "" {
		if err := h.identity.Logout(r.Context(), token); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	h.sessionsChanged(r.Context())
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h authHandlers) me(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	writeJSON(w, http.StatusOK, struct {
		ID       string `json:"id"`
		Email    string `json:"email"`
		Verified bool   `json:"verified"`
		Admin    bool   `json:"admin"`
	}{user.ID.String(), user.Email, user.Verified, user.Admin})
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
	if !h.limits.checkIP(w, r, limitResendIP) || !readJSON(w, r, &body) {
		return
	}
	if !h.limits.checkEmail(w, r, limitResendEmail, body.Email) {
		return
	}
	if err := h.identity.ResendVerification(r.Context(), body.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"check_email"})
}

func (h authHandlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if !h.limits.checkIP(w, r, limitPasswordIP) || !readJSON(w, r, &body) {
		return
	}
	if !h.limits.checkEmail(w, r, limitPasswordEmail, body.Email) {
		return
	}
	if err := h.identity.RequestPasswordReset(r.Context(), body.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, statusBody{"check_email"})
}

func (h authHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !h.limits.checkIP(w, r, limitPasswordIP) || !readJSON(w, r, &body) {
		return
	}
	if err := h.identity.ResetPassword(r.Context(), body.Token, body.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	h.sessionsChanged(r.Context())
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, statusBody{"password_changed"})
}

// fail turns an identity error into a response. Unknown errors are our fault:
// their details go to the log and never to the client.
func (h authHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrInvalidEmail):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_email", "Enter a valid email address.")
	case errors.Is(err, identity.ErrPasswordLength):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_password", "Use a password of 10 to 128 characters.")
	case errors.Is(err, identity.ErrBadLogin):
		writeError(w, r, http.StatusUnauthorized, "bad_login", "The email or password is wrong.")
	case errors.Is(err, identity.ErrUnavailable):
		h.log.ErrorContext(r.Context(), "sessions unavailable", "error", err)
		writeUnavailable(w, r)
	case errors.Is(err, identity.ErrInvalidToken):
		writeError(w, r, http.StatusUnprocessableEntity, "invalid_link", "This link is no longer valid. Request a new one.")
	default:
		writeInternalError(w, r, h.log, err)
	}
}
