package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/observability"
	app "github.com/bensuskins/family-hub/internal/application/commute"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type displayTestPrefs struct {
	value app.DisplayPreferences
	err   error
}

func (fake displayTestPrefs) Preferences(context.Context, string) (app.DisplayPreferences, error) {
	return fake.value, fake.err
}

type displayTestZone struct{}

func (displayTestZone) Timezone(context.Context) app.DisplayTimezone {
	return app.DisplayTimezone{Value: "UTC"}
}

type displayTestRail struct{}

func (displayTestRail) Fetch(context.Context, string, string, int) (app.DisplayBoard, error) {
	return app.DisplayBoard{}, errors.New("rail down")
}

type displayCommuteOperationResponsesCase struct {
	name   string
	prefs  displayTestPrefs
	status int
	want   string
}

func TestDisplayCommuteOperationResponses(t *testing.T) {
	cases := []displayCommuteOperationResponsesCase{{"setup", displayTestPrefs{}, 200, "setup_required"}, {"lookup error", displayTestPrefs{err: errors.New("missing")}, 500, ""}, {"provider failure", displayTestPrefs{value: app.DisplayPreferences{Home: "KEL", Work: "LST", Count: 3, ToWork: app.DisplaySchedule{Enabled: true, Weekdays: []int{2}, Start: "07:00", End: "09:00"}}}, 200, "unavailable"}}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) { checkDisplayCommuteOperationResponses(t, test) })
	}
}

func checkDisplayCommuteOperationResponses(t *testing.T, test displayCommuteOperationResponsesCase) {
	service := app.NewDisplayCommute(test.prefs, displayTestZone{}, displayTestRail{}, func() time.Time { return time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC) })
	handler := NewDisplayCommuteHandler(service)
	recorder := httptest.NewRecorder()
	handler.Trains(recorder, httptest.NewRequest(http.MethodGet, "/api/display/trains", nil))
	if recorder.Code != test.status || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if test.want != "" {
		var data map[string]any
		assert.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &data))
		if data["status"] != test.want {
			t.Fatalf("body=%s", recorder.Body.String())
		}
		if _, ok := data["timezone"]; ok != (test.want != "setup_required") {
			t.Fatalf("timezone body=%s", recorder.Body.String())
		}
	}
}

func TestDisplayCommuteRecordsEachRailFailure(t *testing.T) {
	schedule := app.DisplaySchedule{Enabled: true, Weekdays: []int{2}, Start: "07:00", End: "09:00"}
	service := app.NewDisplayCommute(displayTestPrefs{value: app.DisplayPreferences{Home: "KEL", Work: "LST", Count: 3, ToWork: schedule, ToHome: schedule}}, displayTestZone{}, displayTestRail{}, func() time.Time { return time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC) })
	metrics := observability.NewHTTPMetrics()
	handler := metrics.Middleware(http.HandlerFunc(NewDisplayCommuteHandler(service).Trains))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/display/trains", nil))
	recorder := httptest.NewRecorder()
	metrics.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(recorder.Body.String(), `familyhub_dependency_failures_total{dependency="rail",route="unmatched"} 2`) {
		t.Fatalf("metrics %s", recorder.Body.String())
	}
}

func TestDisplayCommuteBoardResponseMatchesExistingJSON(t *testing.T) {
	platform := "4"
	departure := "08:12"
	generated := time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC)
	converted := app.DisplayBoard{Origin: "KEL", Destination: "LST", GeneratedAt: generated, FetchedAt: generated, Timezone: "Europe/London", Trains: []app.DisplayTrain{{ServiceID: "one", Operator: "rail", Platform: &platform, Status: "on_time", ScheduledDeparture: &departure}}}
	expected := []byte(`{"origin":{"code":"KEL"},"destination":{"code":"LST"},"generatedAt":"2026-11-16T08:00:00Z","fetchedAt":"2026-11-16T08:00:00Z","timezone":"Europe/London","trains":[{"serviceId":"one","operator":"rail","platform":"4","status":"on_time","scheduledDeparture":"08:12","expectedDeparture":null,"scheduledArrival":null,"expectedArrival":null,"cancellationReason":null,"delayReason":null}]}`)
	actual := assert.Must(json.Marshal(displayBoardResponseFor(converted)))(t)
	if string(actual) != string(expected) {
		t.Fatalf("expected %s got %s", expected, actual)
	}
}
