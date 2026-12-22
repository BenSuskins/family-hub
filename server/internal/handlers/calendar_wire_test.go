package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestCalendarFeedEventWireContract(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	const identifier = "school"
	clock := time.Date(2026, time.April, 1, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }

	subscriptions := repository.NewICalSubscriptionRepository(database)
	if err := subscriptions.Create(ctx, calendarapp.Subscription{ID: identifier, Name: "School", URL: "https://example.com/calendar.ics", Color: "teal"}); err != nil {
		t.Fatal(err)
	}
	settings := repository.NewSettingsRepository(database)
	if err := settings.Set(ctx, "home_info", `{"timezone":"Local"}`); err != nil {
		t.Fatal(err)
	}
	local := func(day, hour int) string {
		return time.Date(2026, time.April, day, hour, 0, 0, 0, time.Local).Format(time.RFC3339)
	}
	feed := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:timed\r\nSUMMARY:Pick up\r\nDESCRIPTION:Bring pass\r\nLOCATION:Main gate\r\nDTSTART:20260401T150000\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:day\r\nSUMMARY:Open day\r\nDTSTART;VALUE=DATE:20260401\r\nDTEND;VALUE=DATE:20260402\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	if err := subscriptions.UpdateCache(ctx, identifier, feed, clock); err != nil {
		t.Fatal(err)
	}
	chores := choreapp.NewChoreService(repository.NewChoreRepository(database), repository.NewChoreAssignmentRepository(database), repository.NewUserRepository(database), repository.NewChoreSeriesRepository(database))
	fetcher := calendarapp.New(ctx, subscriptions, services.NewICalAdapter(nil), now)
	handler := &APIHandler{calendarView: services.NewCalendarView(settings, chores, fetcher, nil, now)}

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
			if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			var actual, want any
			if err := json.Unmarshal(got.Events, &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(test.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("events = %s; want %s", got.Events, test.want)
			}
		})
	}
}
