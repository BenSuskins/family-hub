package services

import (
	"encoding/json"
	"testing"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
)

func TestCalendarViewAdapterPreservesAllFields(t *testing.T) {
	id := "id"
	n := 3
	at := time.Date(2026, 4, 2, 3, 4, 5, 0, time.UTC)
	chore := choreapp.Chore{IsForecast: true, ID: "c", Name: "n", Description: "d", CreatedByUserID: "u", CategoryID: &id, AssignedToUserID: &id, LastAssignedIndex: 2, EligibleAssignees: []string{"u"}, DueDate: &at, DueTime: &id, RecurrenceType: "daily", RecurrenceValue: "v", RecurOnComplete: true, SeriesID: &id, RecurrenceUntil: &at, RecurrenceCount: &n, Status: "pending", ResolvedAt: &at, ResolvedByUserID: &id, CompletedAt: &at, CompletedByUserID: &id, CreatedAt: at, UpdatedAt: at}
	meal := mealapp.Meal{Date: "2026-04-02", MealType: "dinner", RecipeID: &id, Name: "m", Notes: "n", CreatedByUserID: "u", CreatedAt: at, UpdatedAt: at}
	for _, pair := range []struct {
		name             string
		original, mapped any
	}{{"chore", chore, calendarChoreValues([]choreapp.Chore{chore})[0]}, {"meal", meal, calendarMealValues([]mealapp.Meal{meal})[0]}} {
		t.Run(pair.name, func(t *testing.T) {
			old, err := json.Marshal(pair.original)
			if err != nil {
				t.Fatal(err)
			}
			newValue, err := json.Marshal(pair.mapped)
			if err != nil {
				t.Fatal(err)
			}
			if string(old) != string(newValue) {
				t.Fatalf("original %s, mapped %s", old, newValue)
			}
		})
	}
}
