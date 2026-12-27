package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/features"
	"github.com/bensuskins/family-hub/internal/adapters/ical"
	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/google/uuid"
)

func TestCalendarIncludesTheLastDayAndOverlappingEvents(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	subscriptions := sqlite.NewICalSubscriptionRepository(database)
	ctx := context.Background()
	assert.NoError(t, subscriptions.Create(ctx, calendarapp.Subscription{ID: "calendar", Name: "Calendar", URL: "https://example.com/calendar.ics"}))
	feed := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:overlap\r\nSUMMARY:Across months\r\nDTSTART:20260331T230000Z\r\nDTEND:20260401T020000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:last\r\nSUMMARY:Last day\r\nDTSTART:20260430T120000Z\r\nDTEND:20260430T130000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:next\r\nSUMMARY:Next month\r\nDTSTART:20260501T000000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:ended\r\nSUMMARY:Ends at start\r\nDTSTART:20260331T220000Z\r\nDTEND:20260401T000000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	assert.NoError(t, subscriptions.UpdateCache(ctx, "calendar", feed, time.Now()))
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{
		OIDCSubject: "calendar-test", Email: "calendar@example.com", Name: "Calendar User", Role: userapp.RoleAdmin,
	})
	assert.NoError(t, err)
	chores := sqlite.NewChoreRepository(database)
	meals := sqlite.NewMealPlanRepository(database)
	for _, value := range []string{"2026-04-01T00:00:00Z", "2026-04-30T23:59:59Z", "2026-05-01T00:00:00Z"} {
		due, err := time.Parse(time.RFC3339, value)
		assert.NoError(t, err)
		assert.Must(chores.Create(ctx, choreapp.Chore{Name: value, DueDate: &due, CreatedByUserID: user.ID}))(t)
		assert.NoError(t, meals.Upsert(ctx, mealapp.Meal{Date: due.Format(DateFormat), MealType: mealapp.Type("dinner"), Name: value, CreatedByUserID: user.ID}))
	}
	icalFetcher := calendarapp.New(context.Background(), subscriptions, ical.NewICalAdapter(nil), nil)
	handler := &APIHandler{
		choreService: choreapp.NewChoreService(choreapp.Dependencies{
			Chores: chores, Assignments: sqlite.NewChoreAssignmentRepository(database), Users: sqlite.NewUserRepository(database), Series: sqlite.NewChoreSeriesRepository(database),
			ParseRecurrence: recurrence.Parse, NewID: uuid.NewString, Now: time.Now, Timezone: testutil.HouseholdTimezone,
		}),
		mealService: mealapp.New(meals),
	}
	handler.calendarView = features.NewCalendarView(nil, handler.choreService, icalFetcher, handler.mealService, time.Now)

	response := httptest.NewRecorder()
	handler.ListCalendar(response, httptest.NewRequest(http.MethodGet, "/api/calendar?view=month&month=2026-04", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	var calendar struct {
		Events []struct{ Title string } `json:"events"`
		Chores []choreapp.Chore         `json:"chores"`
		Meals  []mealapp.Meal           `json:"meals"`
	}
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &calendar))
	if len(calendar.Events) != 2 || calendar.Events[0].Title != "Across months" || calendar.Events[1].Title != "Last day" {
		t.Fatalf("events = %+v; want Across months and Last day", calendar.Events)
	}
	if len(calendar.Chores) != 2 || len(calendar.Meals) != 2 {
		t.Fatalf("chores = %d, meals = %d; want 2 each", len(calendar.Chores), len(calendar.Meals))
	}
	dayResponse := httptest.NewRecorder()
	handler.ListCalendar(dayResponse, httptest.NewRequest(http.MethodGet, "/api/calendar?view=day&date=2026-04-30", nil))
	assert.NoError(t, json.Unmarshal(dayResponse.Body.Bytes(), &calendar))
	if len(calendar.Events) != 1 || len(calendar.Chores) != 1 || len(calendar.Meals) != 1 {
		t.Fatalf("last day: events = %d, chores = %d, meals = %d; want 1 each", len(calendar.Events), len(calendar.Chores), len(calendar.Meals))
	}
}
