package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

// traced starts a trace for every request. WithPublicEndpointFn means a caller's
// own trace id is only linked, so strangers can't write into our traces.
// Docker's health checks are left out: there are many, and they say little.
func traced(tracer trace.TracerProvider) func(http.Handler) http.Handler {
	return otelhttp.NewMiddleware("http",
		otelhttp.WithTracerProvider(tracer),
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/healthz" && r.URL.Path != "/readyz" }),
		otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }),
	)
}

// recordRequests logs and measures every request.
func recordRequests(log *slog.Logger, reg prometheus.Registerer) func(http.Handler) http.Handler {
	total := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total", Help: "Requests answered.",
	}, []string{"method", "route", "status"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_request_duration_seconds", Help: "Time taken to answer a request.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})
	reg.MustRegister(total, duration)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 { // The handler wrote nothing, so Go sends a 200.
				status = http.StatusOK
			}
			// chi only knows the route after it has handled the request.
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			took := time.Since(start)
			total.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
			duration.WithLabelValues(r.Method, route).Observe(took.Seconds())

			// Docker probes every two seconds. Healthy answers are just noise.
			if probe := route == "/healthz" || route == "/readyz"; probe && status == http.StatusOK {
				return
			}
			// The path is left out, because it could contain private values.
			log.InfoContext(r.Context(), "request",
				"method", r.Method, "route", route, "status", status,
				"duration_ms", float64(took.Microseconds())/1000)
		})
	}
}

// recoverPanics keeps one broken request from stopping the whole server.
func recoverPanics(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					// net/http uses this panic on purpose to drop a connection.
					panic(p)
				}
				log.ErrorContext(r.Context(), "panic", "error", fmt.Sprint(p), "stack", string(debug.Stack()))
				writeError(w, r, http.StatusInternalServerError, "internal", "Something went wrong on our side.")
			}()
			next.ServeHTTP(w, r)
		})
	}
}
