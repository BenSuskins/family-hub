package calendar

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrViewLocationDecode = errors.New("decode household timezone")
	ErrViewDate           = errors.New("invalid date")
	ErrViewMonth          = errors.New("invalid month")
	ErrViewYear           = errors.New("invalid year")
	ErrViewChores         = errors.New("load chores")
	ErrViewForecast       = errors.New("load chore forecast")
)

type ViewChore struct {
	IsForecast                             bool
	ID, Name, Description, CreatedByUserID string
	CategoryID, AssignedToUserID           *string
	LastAssignedIndex                      int
	EligibleAssignees                      []string
	DueDate                                *time.Time
	DueTime                                *string
	RecurrenceType, RecurrenceValue        string
	RecurOnComplete                        bool
	SeriesID                               *string
	RecurrenceUntil                        *time.Time
	RecurrenceCount                        *int
	Status                                 string
	ResolvedAt                             *time.Time
	ResolvedByUserID                       *string
	CompletedAt                            *time.Time
	CompletedByUserID                      *string
	CreatedAt, UpdatedAt                   time.Time
}
type ViewMeal struct {
	Date, MealType               string
	RecipeID                     *string
	Name, Notes, CreatedByUserID string
	CreatedAt, UpdatedAt         time.Time
}
type ViewLocation interface {
	Location(context.Context) (*time.Location, error)
}
type ViewChores interface {
	Chores(context.Context, time.Time, time.Time) ([]ViewChore, error)
	Forecast(context.Context, time.Time, time.Time) ([]ViewChore, error)
}
type ViewEvents interface {
	Events(context.Context, time.Time, time.Time) ([]Event, error)
}
type ViewMeals interface {
	Meals(context.Context, string, string) ([]ViewMeal, error)
}
type ViewFailureSource string

const (
	ViewFailureLocation ViewFailureSource = "location"
	ViewFailureEvents   ViewFailureSource = "events"
	ViewFailureMeals    ViewFailureSource = "meals"
)

type ViewQuery struct {
	View, Date, Month, Year string
	OnFailure               func(ViewFailureSource, error)
}

func (query ViewQuery) report(source ViewFailureSource, err error) {
	if query.OnFailure != nil {
		query.OnFailure(source, err)
	}
}

type ViewResult struct {
	Chores                                 []ViewChore
	Events                                 []Event
	Meals                                  []ViewMeal
	LocationError, EventsError, MealsError error
}
type ViewService struct {
	location ViewLocation
	chores   ViewChores
	events   ViewEvents
	meals    ViewMeals
	now      func() time.Time
}

func NewView(location ViewLocation, chores ViewChores, events ViewEvents, meals ViewMeals, now func() time.Time) *ViewService {
	return &ViewService{location, chores, events, meals, now}
}

func (service *ViewService) List(ctx context.Context, query ViewQuery) (ViewResult, error) {
	result := ViewResult{Chores: []ViewChore{}, Events: []Event{}, Meals: []ViewMeal{}}
	location := service.viewLocation(ctx, query, &result)
	start, end, err := query.period(service.now().In(location))
	if err != nil {
		return result, err
	}
	if query.View == "year" {
		// A year of daily chores and meals is large, and year views only mark events.
		service.addEvents(ctx, query, start, end, &result)
		return result, nil
	}
	chores, err := service.chores.Chores(ctx, start, end.Add(-time.Nanosecond))
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrViewChores, err)
	}
	forecasts, err := service.chores.Forecast(ctx, start, end)
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrViewForecast, err)
	}
	for _, chore := range chores {
		result.Chores = append(result.Chores, copyViewChore(chore))
	}
	for _, chore := range forecasts {
		result.Chores = append(result.Chores, copyViewChore(chore))
	}
	service.addEvents(ctx, query, start, end, &result)
	service.addMeals(ctx, query, start, end, &result)
	return result, nil
}

// viewLocation falls back to UTC when the household location is unknown.
func (service *ViewService) viewLocation(ctx context.Context, query ViewQuery, result *ViewResult) *time.Location {
	if service.location == nil {
		return time.UTC
	}
	location, err := service.location.Location(ctx)
	if err != nil {
		result.LocationError = err
		query.report(ViewFailureLocation, err)
		return time.UTC
	}
	if location == nil {
		return time.UTC
	}
	return location
}

func (query ViewQuery) period(now time.Time) (start, end time.Time, err error) {
	if query.View == "year" {
		return query.yearPeriod(now)
	}
	if query.View != "week" && query.View != "day" {
		return query.monthPeriod(now)
	}
	date := now
	if query.Date != "" {
		date, err = time.ParseInLocation("2006-01-02", query.Date, now.Location())
		if err != nil {
			return time.Time{}, time.Time{}, ErrViewDate
		}
	}
	offset, days := 0, 1
	if query.View == "week" {
		offset, days = (int(date.Weekday())+6)%7, 7
	}
	start = time.Date(date.Year(), date.Month(), date.Day()-offset, 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 0, days), nil
}

func (query ViewQuery) monthPeriod(now time.Time) (start, end time.Time, err error) {
	month := query.Month
	if month == "" {
		month = now.Format("2006-01")
	}
	start, err = time.ParseInLocation("2006-01", month, now.Location())
	if err != nil {
		return time.Time{}, time.Time{}, ErrViewMonth
	}
	return start, start.AddDate(0, 1, 0), nil
}

func (query ViewQuery) yearPeriod(now time.Time) (start, end time.Time, err error) {
	year := query.Year
	if year == "" {
		year = now.Format("2006")
	}
	start, err = time.ParseInLocation("2006", year, now.Location())
	if err != nil {
		return time.Time{}, time.Time{}, ErrViewYear
	}
	return start, start.AddDate(1, 0, 0), nil
}

func (service *ViewService) addEvents(ctx context.Context, query ViewQuery, start, end time.Time, result *ViewResult) {
	if service.events == nil {
		return
	}
	events, err := service.events.Events(ctx, start, end)
	if err != nil {
		result.EventsError = err
		query.report(ViewFailureEvents, err)
		return
	}
	for _, event := range events {
		event.EndTime = copyViewPointer(event.EndTime)
		result.Events = append(result.Events, event)
	}
}

func (service *ViewService) addMeals(ctx context.Context, query ViewQuery, start, end time.Time, result *ViewResult) {
	if service.meals == nil {
		return
	}
	meals, err := service.meals.Meals(ctx, start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02"))
	if err != nil {
		result.MealsError = err
		query.report(ViewFailureMeals, err)
		return
	}
	for _, meal := range meals {
		meal.RecipeID = copyViewPointer(meal.RecipeID)
		result.Meals = append(result.Meals, meal)
	}
}

func copyViewPointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func copyViewChore(chore ViewChore) ViewChore {
	chore.CategoryID = copyViewPointer(chore.CategoryID)
	chore.AssignedToUserID = copyViewPointer(chore.AssignedToUserID)
	if chore.EligibleAssignees != nil {
		chore.EligibleAssignees = append([]string{}, chore.EligibleAssignees...)
	}
	chore.DueDate = copyViewPointer(chore.DueDate)
	chore.DueTime = copyViewPointer(chore.DueTime)
	chore.SeriesID = copyViewPointer(chore.SeriesID)
	chore.RecurrenceUntil = copyViewPointer(chore.RecurrenceUntil)
	chore.RecurrenceCount = copyViewPointer(chore.RecurrenceCount)
	chore.ResolvedAt = copyViewPointer(chore.ResolvedAt)
	chore.ResolvedByUserID = copyViewPointer(chore.ResolvedByUserID)
	chore.CompletedAt = copyViewPointer(chore.CompletedAt)
	chore.CompletedByUserID = copyViewPointer(chore.CompletedByUserID)
	return chore
}
