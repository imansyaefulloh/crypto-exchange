package api

import "net/http"

// protectResponses tells browsers to treat our answers as data only. If an
// attacker ever got a script into one, the browser wouldn't run it.
// The pages themselves get their headers from Nginx.
func protectResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
