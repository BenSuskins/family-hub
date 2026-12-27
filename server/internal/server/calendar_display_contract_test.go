package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestOpenAPICalendarReadAndAccessContract(t *testing.T) {
	fixture := newContractFixture(t)
	for _, route := range []struct{ path, token, wrong string }{{"/api/calendar", "member", "display"}, {"/api/display/calendar", "display", "member"}} {
		for _, token := range []string{"", route.wrong} {
			fixture.expect(t, http.StatusUnauthorized, http.MethodGet, route.path+"?view=day&date=2026-10-25", token, "", true)
		}
		for _, query := range []string{"?view=day&date=not-a-date", "?view=week&date=not-a-date", "?view=month&month=not-a-month", "?view=year&year=not-a-year"} {
			fixture.expect(t, http.StatusBadRequest, http.MethodGet, route.path+query, route.token, "", true)
		}
		response := fixture.expect(t, http.StatusOK, http.MethodGet, route.path+"?view=day&date=2026-10-25", route.token, "", true)
		var body struct {
			Chores       []json.RawMessage `json:"chores"`
			Events       []json.RawMessage `json:"events"`
			Meals        []json.RawMessage `json:"meals"`
			Availability map[string]string `json:"availability"`
		}
		assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
		if body.Chores == nil || body.Events == nil || body.Meals == nil || !reflect.DeepEqual(body.Availability, map[string]string{"events": "available", "meals": "available"}) {
			t.Fatalf("calendar: %s", response.Body.String())
		}
	}
}

func TestOpenAPIDisplayTrainResponseContract(t *testing.T) {
	fixture := newContractFixture(t)
	for _, token := range []string{"", "member"} {
		fixture.expect(t, http.StatusUnauthorized, http.MethodGet, "/api/display/trains", token, "", true)
	}
	ctx := context.Background()
	token, err := sqlite.NewAPITokenRepository(fixture.database).FindByTokenHash(ctx, credentials.Hash("display"))
	assert.NoError(t, err)
	pairing := sqlite.NewDisplayPairingRepository(fixture.database)
	assert.NoError(t, pairing.CreateChallenge(ctx, "display-contract", "secret", time.Now().Add(time.Hour)))
	preferences := testDisplayPreferences{ToWork: testDisplaySchedule{Weekdays: []int{2, 3, 4, 5, 6}, Start: "06:30", End: "09:30"}, ToHome: testDisplaySchedule{Weekdays: []int{2, 3, 4, 5, 6}, Start: "16:00", End: "19:30"}, TrainCount: 3}
	encoded, err := json.Marshal(preferences)
	assert.NoError(t, err)
	assert.Must(fixture.database.ExecContext(ctx, "INSERT INTO paired_displays(id,name,api_token_id,commute_preferences) VALUES(?,?,?,?)", "display-contract", "Kitchen", token.ID, string(encoded)))(t)
	response := fixture.request(t, http.MethodGet, "/api/display/trains", "display", "", true)
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != `{"boards":[],"status":"setup_required"}` {
		t.Fatalf("setup: %d %s", response.Code, response.Body.String())
	}
	preferences.HomeStationCode = "KEL"
	preferences.WorkStationCode = "LST"
	preferences.ToWork.Enabled = false
	preferences.ToHome.Enabled = false
	encoded, err = json.Marshal(preferences)
	assert.NoError(t, err)
	assert.Must(fixture.database.ExecContext(ctx, "UPDATE paired_displays SET commute_preferences=? WHERE id=?", string(encoded), "display-contract"))(t)
	assert.NoError(t, sqlite.NewSettingsRepository(fixture.database).Set(ctx, "home_info", `{"timezone":"invalid/timezone"}`))
	response = fixture.request(t, http.MethodGet, "/api/display/trains", "display", "", true)
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != `{"boards":[],"status":"outside_schedule","timezone":"UTC"}` {
		t.Fatalf("outside schedule: %d %s", response.Code, response.Body.String())
	}
	checkPartialTrains(t, fixture, ctx, preferences)
}

func checkPartialTrains(t *testing.T, fixture *contractFixture, ctx context.Context, preferences testDisplayPreferences) {
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.Contains(request.URL.Path, "/LST/to/KEL/") {
			writer.WriteHeader(http.StatusBadGateway)
			return
		}
		assert.Write(t, writer, `{"generatedAt":"2026-10-18T08:00:00+01:00","trainServices":[]}`)
	}))
	defer provider.Close()
	fixture.application = New(fixture.database, config.Config{HuxleyBaseURL: provider.URL, HuxleyAccessToken: "test-provider-token"})
	allDay := testDisplaySchedule{Enabled: true, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, Start: "00:00", End: "00:00"}
	preferences.ToWork = allDay
	preferences.ToHome = allDay
	encoded, err := json.Marshal(preferences)
	assert.NoError(t, err)
	assert.Must(fixture.database.ExecContext(ctx, "UPDATE paired_displays SET commute_preferences=? WHERE id=?", string(encoded), "display-contract"))(t)
	response := fixture.request(t, http.MethodGet, "/api/display/trains", "display", "", true)
	var trains struct {
		Status string            `json:"status"`
		Boards []json.RawMessage `json:"boards"`
	}
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &trains))
	if response.Code != http.StatusOK || trains.Status != "partial" || len(trains.Boards) != 1 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("partial: %d %s", response.Code, response.Body.String())
	}
}

type testDisplaySchedule struct {
	Enabled  bool   `json:"enabled"`
	Weekdays []int  `json:"weekdays"`
	Start    string `json:"start"`
	End      string `json:"end"`
}
type testDisplayPreferences struct {
	ToWork          testDisplaySchedule `json:"toWork"`
	ToHome          testDisplaySchedule `json:"toHome"`
	HomeStationCode string              `json:"homeStationCode"`
	WorkStationCode string              `json:"workStationCode"`
	TrainCount      int                 `json:"trainCount"`
}
