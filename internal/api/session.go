package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"crypto-exchange/internal/identity"
)

// Browsers accept a cookie with the __Host- prefix only when it is Secure and
// belongs to exactly this site. (They treat http://localhost as secure.)
const sessionCookie = "__Host-session"

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		MaxAge:   int(identity.SessionLifetime.Seconds()),
		HttpOnly: true, // JavaScript can't read it.
		Secure:   true, // Never sent without encryption.
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// userKey is private to this package, so nothing else can put a user into a
// request.
type userKey struct{}

// currentUser returns the user that requireUser found.
func currentUser(ctx context.Context) identity.User {
	return ctx.Value(userKey{}).(identity.User)
}

// requireUser lets only logged-in users through.
func requireUser(log *slog.Logger, ids identityService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := sessionToken(r)
			if token == "" {
				writeError(w, r, http.StatusUnauthorized, "not_logged_in", "Log in to continue.")
				return
			}
			user, err := ids.UserBySession(r.Context(), token)
			switch {
			case errors.Is(err, identity.ErrNoSession):
				writeError(w, r, http.StatusUnauthorized, "not_logged_in", "Your session has ended. Log in again.")
			case errors.Is(err, identity.ErrUnavailable):
				log.ErrorContext(r.Context(), "sessions unavailable", "error", err)
				writeUnavailable(w, r)
			case err != nil:
				writeInternalError(w, r, log, err)
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
			}
		})
	}
}

// requireVerified lets only users through who have verified their email. It
// must come after requireUser.
func requireVerified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !currentUser(r.Context()).Verified {
			writeError(w, r, http.StatusForbidden, "email_not_verified", "Verify your email first.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
