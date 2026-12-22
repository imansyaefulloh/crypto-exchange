package api

import (
	"encoding/json"
	"net/http"

	"go.opentelemetry.io/otel/trace"
)

// writeError sends the one error shape every client can rely on. The trace id
// lets a user report a problem that we can then find in the logs.
func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	type detail struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		TraceID string `json:"trace_id"`
	}
	writeJSON(w, status, map[string]detail{"error": {
		Code: code, Message: message,
		TraceID: trace.SpanContextFromContext(r.Context()).TraceID().String(),
	}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// An error here means the client has gone away, so nobody is left to tell.
	_ = json.NewEncoder(w).Encode(body)
}
