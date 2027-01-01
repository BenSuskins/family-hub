package observability_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/observability"
	"github.com/go-chi/chi/v5"
)

// The Grafana dashboard in the Homelab repo reads these names and labels.
func TestMetricsKeepTheNamesThatTheDashboardReads(t *testing.T) {
	metrics := observability.NewHTTPMetrics()
	router := chi.NewRouter()
	router.Use(metrics.Middleware)
	router.Get("/recipes/{id}", func(writer http.ResponseWriter, request *http.Request) {
		observability.RecordDependencyFailure(request, "weather")
		writer.WriteHeader(http.StatusTeapot)
	})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/recipes/secret", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("BREW", "/nowhere", nil))

	recorder := httptest.NewRecorder()
	metrics.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range []string{
		`familyhub_http_requests_total{method="GET",route="/recipes/{id}",status="418"} 1`,
		`familyhub_http_requests_total{method="OTHER",route="unmatched",status="405"} 1`,
		`familyhub_http_request_duration_seconds_bucket{method="GET",route="/recipes/{id}",status="418",le="0.25"} 1`,
		`familyhub_http_request_duration_seconds_count{method="GET",route="/recipes/{id}",status="418"} 1`,
		`familyhub_dependency_failures_total{dependency="weather",route="/recipes/{id}"} 1`,
	} {
		if !strings.Contains(recorder.Body.String(), line) {
			t.Errorf("missing %s in:\n%s", line, recorder.Body)
		}
	}
}
