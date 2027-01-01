package observability

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type dependencyContextKey struct{}

// LogFailure logs a problem with the request it belongs to and the status that was sent.
// Details are pairs of keys and values, as in slog.
func LogFailure(request *http.Request, status int, message string, details ...any) {
	fields := []any{"method", request.Method, "route", RoutePattern(request), "status", status}
	slog.Error(message, append(fields, details...)...)
}

// RoutePattern returns the matched route template without request-specific path values.
func RoutePattern(request *http.Request) string {
	if routeContext := chi.RouteContext(request.Context()); routeContext != nil && routeContext.RoutePattern() != "" {
		return routeContext.RoutePattern()
	}
	return "unmatched"
}

// HTTPMetrics records request counts, latency and dependency failures. Its labels
// are route templates and known methods, so a client cannot create new series.
type HTTPMetrics struct {
	requests           *prometheus.CounterVec
	durations          *prometheus.HistogramVec
	dependencyFailures *prometheus.CounterVec
	handler            http.Handler
}

func NewHTTPMetrics() *HTTPMetrics {
	requestLabels := []string{"method", "route", "status"}
	metrics := &HTTPMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "familyhub_http_requests_total",
			Help: "Total HTTP requests handled by the Family Hub API.",
		}, requestLabels),
		durations: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "familyhub_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}, requestLabels),
		dependencyFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "familyhub_dependency_failures_total",
			Help: "Total failed calls to optional upstream dependencies.",
		}, []string{"dependency", "route"}),
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(metrics.requests, metrics.durations, metrics.dependencyFailures)
	metrics.handler = promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
	return metrics
}

func (h *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		response := chimiddleware.NewWrapResponseWriter(writer, request.ProtoMajor)
		request = request.WithContext(context.WithValue(request.Context(), dependencyContextKey{}, h))
		next.ServeHTTP(response, request)

		status := response.Status()
		if status == 0 {
			status = http.StatusOK
		}
		labels := []string{metricMethod(request.Method), RoutePattern(request), strconv.Itoa(status)}
		h.requests.WithLabelValues(labels...).Inc()
		h.durations.WithLabelValues(labels...).Observe(time.Since(started).Seconds())
	})
}

func RecordDependencyFailure(request *http.Request, dependency string) {
	if metrics, ok := request.Context().Value(dependencyContextKey{}).(*HTTPMetrics); ok {
		metrics.dependencyFailures.WithLabelValues(dependency, RoutePattern(request)).Inc()
	}
}

func (h *HTTPMetrics) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	h.handler.ServeHTTP(writer, request)
}

func metricMethod(method string) string {
	switch strings.ToUpper(method) {
	case http.MethodGet,
		http.MethodHead,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions:
		return strings.ToUpper(method)
	default:
		return "OTHER"
	}
}
