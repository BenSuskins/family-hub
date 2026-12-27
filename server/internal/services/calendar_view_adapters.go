package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	"github.com/bensuskins/family-hub/internal/repository"
)

type calendarLocation struct{ settings repository.SettingsRepository }

func (adapter calendarLocation) Location(ctx context.Context) (*time.Location, error) {
	name, err := homeTimezone(ctx, adapter.settings)
	if errors.Is(err, errHomeRecord) {
		return nil, fmt.Errorf("%w: %w", calendarapp.ErrViewLocationDecode, err)
	}
	if err != nil {
		return nil, err
	}
	// LoadLocation reads an empty name as UTC.
	return time.LoadLocation(name)
}

type calendarChores struct{ service *choreapp.ChoreService }

func (adapter calendarChores) Chores(ctx context.Context, start, end time.Time) ([]calendarapp.ViewChore, error) {
	items, err := adapter.service.FindChores(ctx, choreapp.ChoreFilter{DueAfter: &start, DueBefore: &end})
	return calendarChoreValues(items), err
}

func (adapter calendarChores) Forecast(ctx context.Context, start, end time.Time) ([]calendarapp.ViewChore, error) {
	items, err := adapter.service.Forecast(ctx, start, end)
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

func (adapter calendarMeals) Meals(ctx context.Context, from, to string) ([]calendarapp.ViewMeal, error) {
	items, err := adapter.service.FindAll(ctx, mealapp.Filter{DateFrom: from, DateTo: to})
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

func NewCalendarView(settings repository.SettingsRepository, chores *choreapp.ChoreService, events *calendarapp.Service, meals *mealapp.Service, now func() time.Time) *calendarapp.ViewService {
	var location calendarapp.ViewLocation
	if settings != nil {
		location = calendarLocation{settings}
	}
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
