package observability

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

var durationBuckets = []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type requestLabels struct {
	method string
	route  string
	status int
}

type requestSeries struct {
	count   uint64
	sum     float64
	buckets []uint64
}

type dependencyLabels struct {
	dependency string
	route      string
}

type dependencyContextKey struct{}

// RoutePattern returns the matched route template without request-specific path values.
// LogFailure logs a problem with the request it belongs to and the status that was sent.
// Details are pairs of keys and values, as in slog.
func LogFailure(request *http.Request, status int, message string, details ...any) {
	fields := []any{"method", request.Method, "route", RoutePattern(request), "status", status}
	slog.Error(message, append(fields, details...)...)
}

func RoutePattern(request *http.Request) string {
	if routeContext := chi.RouteContext(request.Context()); routeContext != nil && routeContext.RoutePattern() != "" {
		return routeContext.RoutePattern()
	}
	return "unmatched"
}

// HTTPMetrics records bounded-cardinality request counts and latency histograms.
type HTTPMetrics struct {
	mutex              sync.RWMutex
	series             map[requestLabels]*requestSeries
	dependencyFailures map[dependencyLabels]uint64
}

func NewHTTPMetrics() *HTTPMetrics {
	return &HTTPMetrics{
		series:             make(map[requestLabels]*requestSeries),
		dependencyFailures: make(map[dependencyLabels]uint64),
	}
}

func (h *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		response := chimiddleware.NewWrapResponseWriter(writer, request.ProtoMajor)
		request = request.WithContext(context.WithValue(request.Context(), dependencyContextKey{}, h))
		next.ServeHTTP(response, request)

		route := RoutePattern(request)
		status := response.Status()
		if status == 0 {
			status = http.StatusOK
		}
		h.observe(requestLabels{
			method: metricMethod(request.Method),
			route:  route,
			status: status,
		}, time.Since(started).Seconds())
	})
}

func RecordDependencyFailure(request *http.Request, dependency string) {
	metrics, ok := request.Context().Value(dependencyContextKey{}).(*HTTPMetrics)
	if !ok {
		return
	}
	route := RoutePattern(request)
	metrics.mutex.Lock()
	defer metrics.mutex.Unlock()
	metrics.dependencyFailures[dependencyLabels{dependency: dependency, route: route}]++
}

func (h *HTTPMetrics) ServeHTTP(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	h.writePrometheus(writer)
}

func (h *HTTPMetrics) observe(labels requestLabels, duration float64) {
	h.mutex.Lock()
	defer h.mutex.Unlock()

	series := h.series[labels]
	if series == nil {
		series = &requestSeries{buckets: make([]uint64, len(durationBuckets))}
		h.series[labels] = series
	}
	series.count++
	series.sum += duration
	for index, bound := range durationBuckets {
		if duration <= bound {
			series.buckets[index]++
		}
	}
}

func (h *HTTPMetrics) writePrometheus(writer http.ResponseWriter) {
	labels, seriesByLabels := h.requests()
	dependencies, failures := h.failures()

	var body bytes.Buffer
	writeRequestCounts(&body, labels, seriesByLabels)
	writeRequestDurations(&body, labels, seriesByLabels)
	writeDependencyFailures(&body, dependencies, failures)
	httpresponse.Write(writer, body.Bytes())
}

// requests returns a copy of the recorded series and their labels in order.
func (h *HTTPMetrics) requests() ([]requestLabels, map[requestLabels]requestSeries) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	labels := make([]requestLabels, 0, len(h.series))
	seriesByLabels := make(map[requestLabels]requestSeries, len(h.series))
	for key := range h.series {
		labels = append(labels, key)
		series := h.series[key]
		seriesByLabels[key] = requestSeries{
			count:   series.count,
			sum:     series.sum,
			buckets: append([]uint64(nil), series.buckets...),
		}
	}
	sort.Slice(labels, func(left, right int) bool {
		if labels[left].route != labels[right].route {
			return labels[left].route < labels[right].route
		}
		if labels[left].method != labels[right].method {
			return labels[left].method < labels[right].method
		}
		return labels[left].status < labels[right].status
	})
	return labels, seriesByLabels
}

func (h *HTTPMetrics) failures() ([]dependencyLabels, map[dependencyLabels]uint64) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	labels := make([]dependencyLabels, 0, len(h.dependencyFailures))
	failures := make(map[dependencyLabels]uint64, len(h.dependencyFailures))
	for key, count := range h.dependencyFailures {
		labels = append(labels, key)
		failures[key] = count
	}
	sort.Slice(labels, func(left, right int) bool {
		if labels[left].dependency != labels[right].dependency {
			return labels[left].dependency < labels[right].dependency
		}
		return labels[left].route < labels[right].route
	})
	return labels, failures
}

func writeRequestCounts(body *bytes.Buffer, labels []requestLabels, seriesByLabels map[requestLabels]requestSeries) {
	fmt.Fprintln(body, "# HELP familyhub_http_requests_total Total HTTP requests handled by the Family Hub API.")
	fmt.Fprintln(body, "# TYPE familyhub_http_requests_total counter")
	for _, key := range labels {
		series := seriesByLabels[key]
		fmt.Fprintf(
			body,
			"familyhub_http_requests_total{method=%q,route=%q,status=%q} %d\n",
			key.method,
			key.route,
			strconv.Itoa(key.status),
			series.count,
		)
	}
}

func writeRequestDurations(body *bytes.Buffer, labels []requestLabels, seriesByLabels map[requestLabels]requestSeries) {
	fmt.Fprintln(body, "# HELP familyhub_http_request_duration_seconds HTTP request duration in seconds.")
	fmt.Fprintln(body, "# TYPE familyhub_http_request_duration_seconds histogram")
	for _, key := range labels {
		series := seriesByLabels[key]
		for index, bound := range durationBuckets {
			fmt.Fprintf(
				body,
				"familyhub_http_request_duration_seconds_bucket{method=%q,route=%q,status=%q,le=%q} %d\n",
				key.method,
				key.route,
				strconv.Itoa(key.status),
				strconv.FormatFloat(bound, 'f', -1, 64),
				series.buckets[index],
			)
		}
		fmt.Fprintf(
			body,
			"familyhub_http_request_duration_seconds_bucket{method=%q,route=%q,status=%q,le=\"+Inf\"} %d\n",
			key.method,
			key.route,
			strconv.Itoa(key.status),
			series.count,
		)
		fmt.Fprintf(
			body,
			"familyhub_http_request_duration_seconds_sum{method=%q,route=%q,status=%q} %s\n",
			key.method,
			key.route,
			strconv.Itoa(key.status),
			strconv.FormatFloat(series.sum, 'f', -1, 64),
		)
		fmt.Fprintf(
			body,
			"familyhub_http_request_duration_seconds_count{method=%q,route=%q,status=%q} %d\n",
			key.method,
			key.route,
			strconv.Itoa(key.status),
			series.count,
		)
	}
}

func writeDependencyFailures(body *bytes.Buffer, labels []dependencyLabels, failures map[dependencyLabels]uint64) {
	fmt.Fprintln(
		body,
		"# HELP familyhub_dependency_failures_total Total failed calls to optional upstream dependencies.",
	)
	fmt.Fprintln(body, "# TYPE familyhub_dependency_failures_total counter")
	for _, key := range labels {
		fmt.Fprintf(
			body,
			"familyhub_dependency_failures_total{dependency=%q,route=%q} %d\n",
			key.dependency,
			key.route,
			failures[key],
		)
	}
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
