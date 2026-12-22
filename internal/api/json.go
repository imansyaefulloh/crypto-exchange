package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const maxBodyBytes = 64 << 10

// readJSON fills dst from the request body. When it returns false, it has
// already sent the error response.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	// Plain HTML forms can't send JSON, so this also blocks a common way for
	// other websites to act on behalf of our users.
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request as application/json.")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		// The body must contain one value and nothing after it.
		if _, extra := dec.Token(); !errors.Is(extra, io.EOF) {
			err = errors.New("unexpected data after the JSON value")
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case err == nil:
		return true
	case errors.As(err, &tooLarge):
		writeError(w, r, http.StatusRequestEntityTooLarge, "too_large", "The request is too large.")
	default:
		writeError(w, r, http.StatusBadRequest, "invalid_json", "The request isn't valid JSON for this address.")
	}
	return false
}
