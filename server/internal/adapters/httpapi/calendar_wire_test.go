package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/features"
	"github.com/bensuskins/family-hub/internal/adapters/ical"
	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/adapters/storedsettings"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/google/uuid"
)

func TestCalendarFeedEventWireContract(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	const identifier = "school"
	clock := time.Date(2026, time.April, 1, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }

	subscriptions := sqlite.NewICalSubscriptionRepository(database)
	assert.NoError(t, subscriptions.Create(ctx, calendarapp.Subscription{ID: identifier, Name: "School", URL: "https://example.com/calendar.ics", Color: "teal"}))
	settings := sqlite.NewSettingsRepository(database)
	assert.NoError(t, settings.Set(ctx, "home_info", `{"timezone":"Local"}`))
	local := func(day, hour int) string {
		return time.Date(2026, time.April, day, hour, 0, 0, 0, time.Local).Format(time.RFC3339)
	}
	feed := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:timed\r\nSUMMARY:Pick up\r\nDESCRIPTION:Bring pass\r\nLOCATION:Main gate\r\nDTSTART:20260401T150000\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:day\r\nSUMMARY:Open day\r\nDTSTART;VALUE=DATE:20260401\r\nDTEND;VALUE=DATE:20260402\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	assert.NoError(t, subscriptions.UpdateCache(ctx, identifier, feed, clock))
	chores := choreapp.NewChoreService(choreapp.Dependencies{
		Chores: sqlite.NewChoreRepository(database), Assignments: sqlite.NewChoreAssignmentRepository(database), Users: sqlite.NewUserRepository(database), Series: sqlite.NewChoreSeriesRepository(database),
		ParseRecurrence: recurrence.Parse, NewID: uuid.NewString, Now: time.Now, Timezone: testutil.HouseholdTimezone,
	})
	fetcher := calendarapp.New(ctx, subscriptions, ical.NewICalAdapter(nil), now)
	handler := &APIHandler{calendarView: features.NewCalendarView(storedsettings.NewCalendarLocation(settings), chores, fetcher, nil, now)}

	for _, test := range []struct {
		name, date, want string
	}{
		{"feed order and fields", "2026-04-01", fmt.Sprintf(`[
			{"ID":"school-day","Title":"Open day","Description":"","Location":"","StartTime":"%s","EndTime":"%s","AllDay":true,"Color":"teal","CategoryID":null,"CreatedByUserID":"","CreatedAt":"0001-01-01T00:00:00Z","UpdatedAt":"0001-01-01T00:00:00Z"},
			{"ID":"school-timed","Title":"Pick up","Description":"Bring pass","Location":"Main gate","StartTime":"%s","EndTime":null,"AllDay":false,"Color":"teal","CategoryID":null,"CreatedByUserID":"","CreatedAt":"0001-01-01T00:00:00Z","UpdatedAt":"0001-01-01T00:00:00Z"}
		]`, local(1, 0), local(2, 0), local(1, 15))},
		{"empty array, not null", "2026-04-02", "[]"},
	} {
		t.Run(test.name, func(t *testing.T) {
			res := httptest.NewRecorder()
			handler.ListCalendar(res, httptest.NewRequest(http.MethodGet, "/api/calendar?view=day&date="+test.date, nil))
			if res.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", res.Code, res.Body.String())
			}
			var got struct{ Events json.RawMessage }
			assert.NoError(t, json.Unmarshal(res.Body.Bytes(), &got))
			var actual, want any
			assert.NoError(t, json.Unmarshal(got.Events, &actual))
			assert.NoError(t, json.Unmarshal([]byte(test.want), &want))
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("events = %s; want %s", got.Events, test.want)
			}
		})
	}
}
