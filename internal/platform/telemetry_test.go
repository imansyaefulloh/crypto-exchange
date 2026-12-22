package platform

import (
	"context"
	"slices"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// countRoots starts n traces of one kind and returns how many were kept.
func countRoots(t *testing.T, percent, n int, kind trace.SpanKind) int {
	t.Helper()
	kept := tracetest.NewInMemoryExporter()
	provider := NewTracer("test", kept, percent)
	for range n {
		_, span := provider.Tracer("test").Start(t.Context(), "work", trace.WithSpanKind(kind))
		span.End()
	}
	if err := provider.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}
	return len(kept.GetSpans())
}

func TestTracer_OnlyRequestsStartATrace(t *testing.T) {
	t.Parallel()
	if n := countRoots(t, 100, 20, trace.SpanKindServer); n != 20 {
		t.Errorf("kept %d of 20 requests, want all", n)
	}
	// Index ticks reach the engine without a trace, and the bots call as clients.
	for _, kind := range []trace.SpanKind{trace.SpanKindInternal, trace.SpanKindClient, trace.SpanKindProducer, trace.SpanKindConsumer} {
		if n := countRoots(t, 100, 20, kind); n != 0 {
			t.Errorf("kept %d traces started by a %s, want none", n, kind)
		}
	}
}

func TestTracer_KeepsAShareOfTheRequests(t *testing.T) {
	t.Parallel()
	const requests = 2000 // More would overflow the exporter's queue.
	if n := countRoots(t, 10, requests, trace.SpanKindServer); n < requests/20 || n > requests*3/20 {
		t.Errorf("kept %d of %d requests, want about 10%%", n, requests)
	}
}

func TestTracer_FollowsTheDecisionOfTheCaller(t *testing.T) {
	t.Parallel()
	for _, sampled := range []bool{true, false} {
		kept := tracetest.NewInMemoryExporter()
		provider := NewTracer("test", kept, 100)
		caller := trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, Remote: true, TraceFlags: trace.TraceFlags(0).WithSampled(sampled),
		})
		ctx := trace.ContextWithRemoteSpanContext(context.Background(), caller)

		_, span := provider.Tracer("test").Start(ctx, "work", trace.WithSpanKind(trace.SpanKindServer))
		span.End()
		if err := provider.ForceFlush(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got := len(kept.GetSpans()) == 1; got != sampled {
			t.Errorf("caller sampled = %t, but we kept it = %t", sampled, got)
		}
	}
}

func TestTracer_SendsOnlyKnownFacts(t *testing.T) {
	t.Parallel()
	kept := tracetest.NewInMemoryExporter()
	provider := NewTracer("test", kept, 100)
	_, span := provider.Tracer("test").Start(t.Context(), "work", trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", "GET"), attribute.String("client.address", "203.0.113.7")))
	span.End()
	if err := provider.ForceFlush(t.Context()); err != nil {
		t.Fatal(err)
	}

	want := []attribute.KeyValue{attribute.String("http.request.method", "GET")}
	if got := kept.GetSpans()[0].Attributes; !slices.Equal(got, want) {
		t.Errorf("attributes = %v, want %v", got, want)
	}
}
