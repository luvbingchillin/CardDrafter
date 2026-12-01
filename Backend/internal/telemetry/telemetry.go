package telemetry

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

var (
	// HTTPRequestsTotal tracks total HTTP requests partitioned by method, route pattern, and status code.
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "cardsim_http_requests_total",
			Help: "Total number of HTTP requests handled by the Go backend.",
		},
		[]string{"method", "route", "status"},
	)

	// HTTPRequestDuration measures HTTP handler latency in seconds.
	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "cardsim_http_request_duration_seconds",
			Help:    "Histogram of HTTP request durations in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route"},
	)

	// ActiveDraftRooms tracks live in-memory draft room actors managed by Hub.
	ActiveDraftRooms = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "cardsim_active_draft_rooms",
			Help: "Current number of active in-memory draft rooms.",
		},
	)

	// TODO(learning-track-A): Add custom domain metrics here!
	// Example ideas:
	//   - PacksOpenedTotal (CounterVec partitioned by set_code) incremented in PackService.OpenPack
	//   - SimulationDuration (Histogram) observed in SimulationService.RunSimulation
)

// InitTracer configures the global OpenTelemetry TracerProvider and W3C TraceContext propagator.
// When OTEL_EXPORTER_OTLP_ENDPOINT is unset, tracing stays active in-process without exporting
// so local development and unit tests never fail waiting for Jaeger/Collector.
func InitTracer(ctx context.Context, serviceName string) (func(context.Context) error, error) {
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to build otel resource: %w", err)
	}

	opts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
	}

	if endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); endpoint != "" {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize OTLP HTTP trace exporter: %w", err)
		}
		opts = append(opts, sdktrace.WithBatcher(exporter))
		slog.Info("OpenTelemetry OTLP trace export enabled", "service", serviceName, "endpoint", endpoint)
	} else {
		slog.Info("OTEL_EXPORTER_OTLP_ENDPOINT not set; OpenTelemetry running without remote export")
	}

	tp := sdktrace.NewTracerProvider(opts...)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown, nil
}

// MetricsHandler exposes the Prometheus scrape endpoint (/metrics).
func MetricsHandler() http.Handler {
	return promhttp.Handler()
}

// statusRecorder captures the HTTP response status while preserving http.Hijacker
// so WebSocket upgrades (gorilla/websocket) pass through transparently.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := sr.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("underlying ResponseWriter does not implement http.Hijacker")
	}
	return hj.Hijack()
}

func (sr *statusRecorder) Flush() {
	if fl, ok := sr.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

// HTTPMetricsMiddleware records request count and latency using Go 1.22+ r.Pattern
// to avoid high-cardinality metric explosions on path parameters like {roomId}.
func HTTPMetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}

		HTTPRequestsTotal.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
		HTTPRequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}
