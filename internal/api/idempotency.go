package api

import "net/http"

// idempotencyKey returns the key that the client chose for this request. If the
// answer gets lost, the client repeats the request with the same key, and the
// action still happens only once. When it returns false, it has already
// answered.
func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 100 {
		writeError(w, r, http.StatusBadRequest, "idempotency_key_required",
			"Send an Idempotency-Key header of 1 to 100 characters.")
		return "", false
	}
	return key, true
}
