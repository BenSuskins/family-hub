package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestListMeals_API_UsesWeekParamAsStartDate(t *testing.T) {
	api := newAPIFixture(t)
	for _, date := range []string{"2026-03-13", "2026-03-19", "2026-03-20"} {
		assert.NoError(t, api.meals.Upsert(context.Background(), mealapp.Meal{
			Date: date, MealType: mealapp.Dinner, Name: "Pasta", CreatedByUserID: api.user.ID,
		}))
	}

	response := api.request(t, http.MethodGet, "/api/meals?week=2026-03-13", "", http.StatusOK)
	if meals := decodeResponse[[]mealapp.Meal](t, response); len(meals) != 2 {
		t.Errorf("expected 2 meals (Fri 2026-03-13 through Thu 2026-03-19), got %d", len(meals))
	}
}

func TestListMeals_API_WithoutMeals(t *testing.T) {
	api := newAPIFixture(t)
	api.request(t, http.MethodGet, "/api/meals?week=not-a-date", "", http.StatusBadRequest)
	for _, path := range []string{"/api/meals", "/api/meals?week=2026-03-09"} {
		response := api.request(t, http.MethodGet, path, "", http.StatusOK)
		if body := strings.TrimSpace(response.Body.String()); body != "[]" {
			t.Errorf("%s: expected empty JSON array [], got %s", path, body)
		}
	}
}
