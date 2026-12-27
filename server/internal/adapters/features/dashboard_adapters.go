package features

import (
	"context"
	"time"

	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
)

type DashboardCalendar struct{ Calendar *calendarapp.Service }

func (d DashboardCalendar) Events(ctx context.Context, start, end time.Time) ([]dashboardapp.Event, error) {
	events, err := d.Calendar.Events(ctx, start, end)
	if err != nil {
		return nil, err
	}
	result := make([]dashboardapp.Event, len(events))
	for i, event := range events {
		result[i] = dashboardapp.Event{
			ID:          event.ID,
			Title:       event.Title,
			Description: event.Description,
			Location:    event.Location,
			StartTime:   event.StartTime,
			EndTime:     event.EndTime,
			AllDay:      event.AllDay,
			Color:       event.Color,
		}
	}
	return result, nil
}

type DashboardBins struct{ service *binsapp.Service }

func NewDashboardBins(service *binsapp.Service) *DashboardBins {
	return &DashboardBins{service: service}
}

func (d *DashboardBins) Collections(ctx context.Context) ([]dashboardapp.BinCollection, error) {
	schedule, err := d.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]dashboardapp.BinCollection, len(schedule.Collections))
	for i, item := range schedule.Collections {
		result[i] = dashboardapp.BinCollection{Date: item.Date, Type: item.Type, Name: item.Name}
	}
	return result, nil
}

type DashboardChores struct{ service *choreapp.Service }

func NewDashboardChores(service *choreapp.Service) *DashboardChores {
	return &DashboardChores{service: service}
}

func (d *DashboardChores) Due(ctx context.Context, now time.Time) ([]dashboardapp.Chore, []dashboardapp.Chore, error) {
	today, overdue, err := d.service.DueTasks(ctx, now)
	if err != nil {
		return nil, nil, err
	}
	return dashboardChores(today), dashboardChores(overdue), nil
}

func dashboardChores(chores []choreapp.Chore) []dashboardapp.Chore {
	if chores == nil {
		return nil
	}
	result := make([]dashboardapp.Chore, len(chores))
	for index, chore := range chores {
		result[index] = dashboardapp.Chore{
			IsForecast:        chore.IsForecast,
			ID:                chore.ID,
			Name:              chore.Name,
			Description:       chore.Description,
			CreatedByUserID:   chore.CreatedByUserID,
			CategoryID:        chore.CategoryID,
			AssignedToUserID:  chore.AssignedToUserID,
			LastAssignedIndex: chore.LastAssignedIndex,
			EligibleAssignees: chore.EligibleAssignees,
			DueDate:           chore.DueDate,
			DueTime:           chore.DueTime,
			RecurrenceType:    string(chore.RecurrenceType),
			RecurrenceValue:   chore.RecurrenceValue,
			RecurOnComplete:   chore.RecurOnComplete,
			SeriesID:          chore.SeriesID,
			RecurrenceUntil:   chore.RecurrenceUntil,
			RecurrenceCount:   chore.RecurrenceCount,
			Status:            string(chore.Status),
			ResolvedAt:        chore.ResolvedAt,
			ResolvedByUserID:  chore.ResolvedByUserID,
			CompletedAt:       chore.CompletedAt,
			CompletedByUserID: chore.CompletedByUserID,
			CreatedAt:         chore.CreatedAt,
			UpdatedAt:         chore.UpdatedAt,
		}
	}
	return result
}

type DashboardMeals struct{ service *mealapp.Service }

func NewDashboardMeals(service *mealapp.Service) *DashboardMeals {
	return &DashboardMeals{service: service}
}

func (d *DashboardMeals) Between(ctx context.Context, from, to string) ([]dashboardapp.Meal, error) {
	meals, err := d.service.FindAll(ctx, mealapp.Filter{DateFrom: from, DateTo: to})
	return dashboardMeals(meals), err
}

func dashboardMeals(meals []mealapp.Meal) []dashboardapp.Meal {
	if meals == nil {
		return nil
	}
	result := make([]dashboardapp.Meal, len(meals))
	for index, meal := range meals {
		result[index] = dashboardapp.Meal{
			Date:            meal.Date,
			MealType:        string(meal.MealType),
			RecipeID:        meal.RecipeID,
			Name:            meal.Name,
			Notes:           meal.Notes,
			CreatedByUserID: meal.CreatedByUserID,
			CreatedAt:       meal.CreatedAt,
			UpdatedAt:       meal.UpdatedAt,
		}
	}
	return result
}
