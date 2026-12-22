package platform

import (
	"bytes"
	"encoding/json"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestNewLogger_AddsServiceAndTraceID(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	span := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}})
	ctx := trace.ContextWithSpanContext(t.Context(), span)

	// With and WithGroup return new loggers, which must keep the trace id.
	NewLogger(&out, "api").With("user", 7).InfoContext(ctx, "hello")

	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("log line %q is not JSON: %v", out.String(), err)
	}
	for key, want := range map[string]any{
		"msg": "hello", "service": "api", "user": 7.0, "trace_id": span.TraceID().String(),
	} {
		if line[key] != want {
			t.Errorf("%s = %v, want %v", key, line[key], want)
		}
	}
}

func TestNewLogger_OmitsTraceIDWithoutATrace(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	NewLogger(&out, "api").InfoContext(t.Context(), "hello")

	if bytes.Contains(out.Bytes(), []byte("trace_id")) {
		t.Errorf("log line has a trace id outside a trace: %s", out.String())
	}
}
