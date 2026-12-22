package platform

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// tracerName marks the spans that our own code makes.
const tracerName = "crypto-exchange"

// NewTraceExporter sends traces to otlpURL. It returns nil when the URL is empty.
func NewTraceExporter(ctx context.Context, otlpURL string) (sdktrace.SpanExporter, error) {
	if otlpURL == "" {
		return nil, nil
	}
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(otlpURL))
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}
	return exporter, nil
}

// NewTracer prepares tracing for one service and keeps the given percentage of
// the requests. Without an exporter, traces still have ids for the logs, but
// aren't sent anywhere. The caller must shut the provider down, which sends the
// last traces.
func NewTracer(service string, exporter sdktrace.SpanExporter, percent int) *sdktrace.TracerProvider {
	opts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))),
		// All services must agree, or a trace would have holes. So only the
		// first one decides, and the others follow.
		sdktrace.WithSampler(sdktrace.ParentBased(requestSampler{sdktrace.TraceIDRatioBased(float64(percent) / 100)})),
	}
	if exporter != nil {
		opts = append(opts, sdktrace.WithBatcher(publicExporter{exporter}))
	}
	return sdktrace.NewTracerProvider(opts...)
}

// requestSampler lets only incoming requests start a trace. Index ticks and bot
// quotes happen many times per second and would hide everything else.
type requestSampler struct{ sdktrace.Sampler }

func (s requestSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	if p.Kind != trace.SpanKindServer {
		return sdktrace.NeverSample().ShouldSample(p)
	}
	return s.Sampler.ShouldSample(p)
}

// publicFacts are the only details that leave a service. Libraries also record
// paths, addresses, and browsers, and a new version could add more. A list of
// what is allowed stays safe; a list of what is forbidden doesn't.
var publicFacts = map[attribute.Key]bool{
	"http.request.method": true, "http.response.status_code": true,
	"rpc.system.name": true, "rpc.method": true, "rpc.status_code": true,
	"error.type": true,
}

// publicExporter removes every other detail before it passes spans on.
type publicExporter struct{ sdktrace.SpanExporter }

func (e publicExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	public := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		public[i] = publicSpan{span}
	}
	if err := e.SpanExporter.ExportSpans(ctx, public); err != nil {
		return fmt.Errorf("send traces: %w", err)
	}
	return nil
}

type publicSpan struct{ sdktrace.ReadOnlySpan }

func (s publicSpan) Attributes() []attribute.KeyValue {
	return slices.DeleteFunc(slices.Clone(s.ReadOnlySpan.Attributes()), func(kv attribute.KeyValue) bool {
		return !publicFacts[kv.Key]
	})
}

// EndSpan finishes a span and marks it when the work failed. The error itself
// belongs in the logs, because its text could contain private values.
func EndSpan(span trace.Span, err error) {
	if err != nil {
		span.SetStatus(codes.Error, "failed, see the logs")
	}
	span.End()
}

// NewMetrics returns a registry that already reports memory, goroutines, and
// other facts about the process.
func NewMetrics() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}

// MetricsHandler serves GET /metrics. Use it on an internal port only.
func MetricsHandler(reg *prometheus.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	return mux
}
