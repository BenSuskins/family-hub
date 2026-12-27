package features

import (
	"context"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
)

type calendarChores struct{ service *choreapp.Service }

func (c calendarChores) Chores(ctx context.Context, start, end time.Time) ([]calendarapp.ViewChore, error) {
	items, err := c.service.FindChores(ctx, choreapp.Filter{DueAfter: &start, DueBefore: &end})
	return calendarChoreValues(items), err
}

func (c calendarChores) Forecast(ctx context.Context, start, end time.Time) ([]calendarapp.ViewChore, error) {
	items, err := c.service.Forecast(ctx, start, end)
	return calendarChoreValues(items), err
}

func calendarChoreValues(items []choreapp.Chore) []calendarapp.ViewChore {
	mapped := dashboardChores(items)
	if mapped == nil {
		return nil
	}
	result := make([]calendarapp.ViewChore, len(mapped))
	for i, item := range mapped {
		result[i] = calendarapp.ViewChore(item)
	}
	return result
}

type calendarMeals struct{ service *mealapp.Service }

func (c calendarMeals) Meals(ctx context.Context, from, to string) ([]calendarapp.ViewMeal, error) {
	items, err := c.service.FindAll(ctx, mealapp.Filter{DateFrom: from, DateTo: to})
	return calendarMealValues(items), err
}

func calendarMealValues(items []mealapp.Meal) []calendarapp.ViewMeal {
	mapped := dashboardMeals(items)
	if mapped == nil {
		return nil
	}
	result := make([]calendarapp.ViewMeal, len(mapped))
	for i, item := range mapped {
		result[i] = calendarapp.ViewMeal(item)
	}
	return result
}

// NewCalendarView joins the features shown in the calendar. A nil location, events or meals is left out.
func NewCalendarView(
	location calendarapp.ViewLocation,
	chores *choreapp.Service,
	events *calendarapp.Service,
	meals *mealapp.Service,
	now func() time.Time,
) *calendarapp.ViewService {
	var eventSource calendarapp.ViewEvents
	if events != nil {
		eventSource = events
	}
	var mealSource calendarapp.ViewMeals
	if meals != nil {
		mealSource = calendarMeals{meals}
	}
	return calendarapp.NewView(location, calendarChores{chores}, eventSource, mealSource, now)
}
