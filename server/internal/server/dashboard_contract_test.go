package server

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	"github.com/bensuskins/family-hub/internal/config"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/models"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type openAPIDashboardRoutesContractCase struct{ path, token, wrong string }

func TestOpenAPIDashboardRoutesContract(t *testing.T) {
	fixture := newContractFixture(t)
	now := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	fixture.application, _ = Compose(t.Context(), fixture.database, config.Config{APIDocsEnabled: true}, Dependencies{Now: func() time.Time { return now }})
	routes := []openAPIDashboardRoutesContractCase{{"/api/dashboard", "member", "display"}, {"/api/display/dashboard", "display", "member"}}
	for _, route := range routes {
		t.Run(route.path+" auth and empty", func(t *testing.T) { checkOpenAPIDashboardRoutesContract(t, fixture, route) })
	}
	ctx := context.Background()
	user, err := repository.NewUserRepository(fixture.database).FindByOIDCSubject(ctx, "member")
	assert.NoError(t, err)
	chore, err := repository.NewChoreRepository(fixture.database).Create(ctx, choreapp.Chore{Name: "Wash dishes", Description: "Kitchen", CreatedByUserID: user.ID, Status: choredomain.StatusPending})
	assert.NoError(t, err)
	location, err := time.LoadLocation("Europe/London")
	assert.NoError(t, err)
	anchor := now.In(location)
	meals := repository.NewMealPlanRepository(fixture.database)
	for offset, name := range map[int]string{-1: "Yesterday", 0: "Soup", 6: "Last day", 7: "Next week"} {
		day := anchor.AddDate(0, 0, offset).Format(time.DateOnly)
		assert.NoError(t, meals.Upsert(ctx, mealapp.Meal{Date: day, MealType: mealapp.Dinner, Name: name, Notes: "Warm", CreatedByUserID: user.ID}))
	}
	tomorrow := anchor.AddDate(0, 0, 1).Format("2006-01-02")
	schedule, err := json.Marshal(models.BinSchedule{Enabled: true, Collections: []models.BinCollection{{Date: tomorrow, Type: "food_caddy", Name: "Food caddy"}, {Date: "1900-01-01", Type: "grey", Name: "Waste"}}})
	assert.NoError(t, err)
	assert.NoError(t, repository.NewSettingsRepository(fixture.database).Set(ctx, "bin_schedule", string(schedule)))
	for _, route := range routes {
		t.Run(route.path+" populated", func(t *testing.T) { checkOpenAPIDashboardRoutesContract2(t, fixture, chore, tomorrow, route) })
	}
}

func checkOpenAPIDashboardRoutesContract2(t *testing.T, fixture *contractFixture, chore choreapp.Chore, tomorrow string, route openAPIDashboardRoutesContractCase) {
	response := fixture.expect(t, http.StatusOK, http.MethodGet, route.path, route.token, "", true)
	var body struct {
		ChoresDueToday int                          `json:"chores_due_today"`
		ChoresOverdue  int                          `json:"chores_overdue"`
		Chores         []map[string]json.RawMessage `json:"chores_due_today_list"`
		MealsThisWeek  int                          `json:"meals_this_week"`
		Meals          []map[string]json.RawMessage `json:"today_meals"`
		Bins           []map[string]string          `json:"bin_collections_tomorrow"`
	}
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	if body.ChoresDueToday != 1 || body.ChoresOverdue != 0 || len(body.Chores) != 1 {
		t.Fatalf("chores: %s", response.Body.String())
	}
	assertFields(t, body.Chores[0], "IsForecast", "ID", "Name", "Description", "CreatedByUserID", "CategoryID", "AssignedToUserID", "LastAssignedIndex", "EligibleAssignees", "DueDate", "DueTime", "RecurrenceType", "RecurrenceValue", "RecurOnComplete", "SeriesID", "RecurrenceUntil", "RecurrenceCount", "Status", "ResolvedAt", "ResolvedByUserID", "CompletedAt", "CompletedByUserID", "CreatedAt", "UpdatedAt")
	var actualID string
	assert.NoError(t, json.Unmarshal(body.Chores[0]["ID"], &actualID))
	if actualID != chore.ID {
		t.Fatalf("chore ID %q", actualID)
	}
	if body.MealsThisWeek != 2 || len(body.Meals) != 1 {
		t.Fatalf("meals: %s", response.Body.String())
	}
	assertFields(t, body.Meals[0], "Date", "MealType", "RecipeID", "Name", "Notes", "CreatedByUserID", "CreatedAt", "UpdatedAt")
	if string(body.Meals[0]["Name"]) != `"Soup"` || string(body.Meals[0]["Notes"]) != `"Warm"` {
		t.Fatalf("meal: %s", response.Body.String())
	}
	if !reflect.DeepEqual(body.Bins, []map[string]string{{"date": tomorrow, "type": "food_caddy", "name": "Food caddy"}}) {
		t.Fatalf("bins: %+v", body.Bins)
	}
}

func checkOpenAPIDashboardRoutesContract(t *testing.T, fixture *contractFixture, route openAPIDashboardRoutesContractCase) {
	for _, token := range []string{"", route.wrong} {
		fixture.expect(t, http.StatusUnauthorized, http.MethodGet, route.path, token, "", false)
	}
	response := fixture.expect(t, http.StatusOK, http.MethodGet, route.path, route.token, "", true)
	var data map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &data))
	for _, field := range []string{"events", "tomorrow_events", "chores_due_today_list", "chores_overdue_list", "today_meals", "bin_collections_tomorrow"} {
		if string(data[field]) != "[]" {
			t.Fatalf("%s = %s, want []", field, data[field])
		}
	}
}

func TestDashboardIsolatesMalformedBinSchedule(t *testing.T) {
	f := newContractFixture(t)
	if err := repository.NewSettingsRepository(f.database).Set(t.Context(), "bin_schedule", "{"); err != nil {
		t.Fatal(err)
	}
	for path, token := range map[string]string{"/api/dashboard": "member", "/api/display/dashboard": "display"} {
		got := f.request(t, http.MethodGet, path, token, "", true)
		var body struct {
			Date        string `json:"household_date"`
			Timezone    string
			Unavailable []string
		}
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != 200 || body.Date == "" || body.Timezone != "Europe/London" || !reflect.DeepEqual(body.Unavailable, []string{"bins"}) {
			t.Fatalf("%s: %d %s %v", path, got.Code, got.Body, err)
		}
	}
}
