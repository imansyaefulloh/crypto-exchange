//go:build integration

package runner_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"crypto-exchange/internal/platform"
)

func TestRun_ContinuesTheTraceOfARequest(t *testing.T) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	f := start(t)
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
	spans := tracetest.NewInMemoryExporter()
	tracer := platform.NewTracer("engine", spans, 100)
	f.cfg.Tracer = tracer
	f.start(t)

	// A command without a trace, like an index tick, and then a user's request.
	f.send(t, deposit("tick", 1))
	ctx, request := tracer.Tracer("test").Start(t.Context(), "request", trace.WithSpanKind(trace.SpanKindServer))
	if err := platform.Publish(ctx, f.client, f.topics.Commands, deposit("d1", 1)); err != nil {
		t.Fatal(err)
	}
	request.End()
	// The next service finds the same trace in the record.
	want := request.SpanContext().TraceID()
	waitCtx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for found := false; !found; {
		if waitCtx.Err() != nil {
			t.Fatal("no events carry the trace of the request")
		}
		for _, record := range f.client.PollFetches(waitCtx).Records() {
			found = found || trace.SpanContextFromContext(platform.RecordContext(t.Context(), record)).TraceID() == want
		}
	}
	if err := f.stop(); err != nil {
		t.Fatal(err)
	}
	if err := tracer.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, span := range spans.GetSpans() {
		names = append(names, span.Name)
		if span.SpanContext.TraceID() != want {
			t.Errorf("%s belongs to another trace", span.Name)
		}
	}
	slices.Sort(names)
	if want := []string{"engine.apply", "publish", "publish", "request"}; !slices.Equal(names, want) {
		t.Errorf("spans = %v, want %v", names, want)
	}
}
