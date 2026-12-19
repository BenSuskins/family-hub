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
)

func TestOpenAPIDashboardRoutesContract(t *testing.T) {
	fixture := newContractFixture(t)
	now := time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC)
	fixture.application, _ = Compose(t.Context(), fixture.database, config.Config{APIDocsEnabled: true}, Dependencies{Now: func() time.Time { return now }})
	routes := []struct{ path, token, wrong string }{{"/api/dashboard", "member", "display"}, {"/api/display/dashboard", "display", "member"}}
	for _, route := range routes {
		t.Run(route.path+" auth and empty", func(t *testing.T) {
			for _, token := range []string{"", route.wrong} {
				response := fixture.request(t, http.MethodGet, route.path, token, "", false)
				if response.Code != http.StatusUnauthorized {
					t.Fatalf("token %q: %d %s", token, response.Code, response.Body.String())
				}
			}
			response := fixture.request(t, http.MethodGet, route.path, route.token, "", true)
			if response.Code != http.StatusOK {
				t.Fatalf("empty: %d %s", response.Code, response.Body.String())
			}
			var data map[string]json.RawMessage
			if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"events", "tomorrow_events", "chores_due_today_list", "chores_overdue_list", "today_meals", "bin_collections_tomorrow"} {
				if string(data[field]) != "[]" {
					t.Fatalf("%s = %s, want []", field, data[field])
				}
			}
		})
	}
	ctx := context.Background()
	user, err := repository.NewUserRepository(fixture.database).FindByOIDCSubject(ctx, "member")
	if err != nil {
		t.Fatal(err)
	}
	chore, err := repository.NewChoreRepository(fixture.database).Create(ctx, choreapp.Chore{Name: "Wash dishes", Description: "Kitchen", CreatedByUserID: user.ID, Status: choredomain.StatusPending})
	if err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	anchor := now.In(location)
	meals := repository.NewMealPlanRepository(fixture.database)
	for offset, name := range map[int]string{-1: "Yesterday", 0: "Soup", 6: "Last day", 7: "Next week"} {
		day := anchor.AddDate(0, 0, offset).Format(time.DateOnly)
		if err := meals.Upsert(ctx, mealapp.Meal{Date: day, MealType: mealapp.Dinner, Name: name, Notes: "Warm", CreatedByUserID: user.ID}); err != nil {
			t.Fatal(err)
		}
	}
	tomorrow := anchor.AddDate(0, 0, 1).Format("2006-01-02")
	schedule, err := json.Marshal(models.BinSchedule{Enabled: true, Collections: []models.BinCollection{{Date: tomorrow, Type: "food_caddy", Name: "Food caddy"}, {Date: "1900-01-01", Type: "grey", Name: "Waste"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.NewSettingsRepository(fixture.database).Set(ctx, "bin_schedule", string(schedule)); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		t.Run(route.path+" populated", func(t *testing.T) {
			response := fixture.request(t, http.MethodGet, route.path, route.token, "", true)
			if response.Code != http.StatusOK {
				t.Fatalf("%d %s", response.Code, response.Body.String())
			}
			var body struct {
				ChoresDueToday int                          `json:"chores_due_today"`
				ChoresOverdue  int                          `json:"chores_overdue"`
				Chores         []map[string]json.RawMessage `json:"chores_due_today_list"`
				MealsThisWeek  int                          `json:"meals_this_week"`
				Meals          []map[string]json.RawMessage `json:"today_meals"`
				Bins           []map[string]string          `json:"bin_collections_tomorrow"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.ChoresDueToday != 1 || body.ChoresOverdue != 0 || len(body.Chores) != 1 {
				t.Fatalf("chores: %s", response.Body.String())
			}
			choreFields := []string{"IsForecast", "ID", "Name", "Description", "CreatedByUserID", "CategoryID", "AssignedToUserID", "LastAssignedIndex", "EligibleAssignees", "DueDate", "DueTime", "RecurrenceType", "RecurrenceValue", "RecurOnComplete", "SeriesID", "RecurrenceUntil", "RecurrenceCount", "Status", "ResolvedAt", "ResolvedByUserID", "CompletedAt", "CompletedByUserID", "CreatedAt", "UpdatedAt"}
			if len(body.Chores[0]) != len(choreFields) {
				t.Fatalf("chore fields: %s", response.Body.String())
			}
			for _, field := range choreFields {
				if _, ok := body.Chores[0][field]; !ok {
					t.Fatalf("missing chore field %s", field)
				}
			}
			var actualID string
			_ = json.Unmarshal(body.Chores[0]["ID"], &actualID)
			if actualID != chore.ID {
				t.Fatalf("chore ID %q", actualID)
			}
			if body.MealsThisWeek != 2 || len(body.Meals) != 1 {
				t.Fatalf("meals: %s", response.Body.String())
			}
			mealFields := []string{"Date", "MealType", "RecipeID", "Name", "Notes", "CreatedByUserID", "CreatedAt", "UpdatedAt"}
			if len(body.Meals[0]) != len(mealFields) {
				t.Fatalf("meal fields: %s", response.Body.String())
			}
			for _, field := range mealFields {
				if _, ok := body.Meals[0][field]; !ok {
					t.Fatalf("missing meal field %s", field)
				}
			}
			if string(body.Meals[0]["Name"]) != `"Soup"` || string(body.Meals[0]["Notes"]) != `"Warm"` {
				t.Fatalf("meal: %s", response.Body.String())
			}
			if !reflect.DeepEqual(body.Bins, []map[string]string{{"date": tomorrow, "type": "food_caddy", "name": "Food caddy"}}) {
				t.Fatalf("bins: %+v", body.Bins)
			}
		})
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
