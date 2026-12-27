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

func (v ViewQuery) report(source ViewFailureSource, err error) {
	if v.OnFailure != nil {
		v.OnFailure(source, err)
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

func NewView(
	location ViewLocation,
	chores ViewChores,
	events ViewEvents,
	meals ViewMeals,
	now func() time.Time,
) *ViewService {
	return &ViewService{location, chores, events, meals, now}
}

func (v *ViewService) List(ctx context.Context, query ViewQuery) (ViewResult, error) {
	result := ViewResult{Chores: []ViewChore{}, Events: []Event{}, Meals: []ViewMeal{}}
	location := v.viewLocation(ctx, query, &result)
	start, end, err := query.period(v.now().In(location))
	if err != nil {
		return result, err
	}
	if query.View == "year" {
		// A year of daily chores and meals is large, and year views only mark events.
		v.addEvents(ctx, query, start, end, &result)
		return result, nil
	}
	chores, err := v.chores.Chores(ctx, start, end.Add(-time.Nanosecond))
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrViewChores, err)
	}
	forecasts, err := v.chores.Forecast(ctx, start, end)
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrViewForecast, err)
	}
	for _, chore := range chores {
		result.Chores = append(result.Chores, copyViewChore(chore))
	}
	for _, chore := range forecasts {
		result.Chores = append(result.Chores, copyViewChore(chore))
	}
	v.addEvents(ctx, query, start, end, &result)
	v.addMeals(ctx, query, start, end, &result)
	return result, nil
}

// viewLocation falls back to UTC when the household location is unknown.
func (v *ViewService) viewLocation(ctx context.Context, query ViewQuery, result *ViewResult) *time.Location {
	if v.location == nil {
		return time.UTC
	}
	location, err := v.location.Location(ctx)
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

func (v ViewQuery) period(now time.Time) (start, end time.Time, err error) {
	if v.View == "year" {
		return v.yearPeriod(now)
	}
	if v.View != "week" && v.View != "day" {
		return v.monthPeriod(now)
	}
	date := now
	if v.Date != "" {
		date, err = time.ParseInLocation("2006-01-02", v.Date, now.Location())
		if err != nil {
			return time.Time{}, time.Time{}, ErrViewDate
		}
	}
	offset, days := 0, 1
	if v.View == "week" {
		offset, days = (int(date.Weekday())+6)%7, 7
	}
	start = time.Date(date.Year(), date.Month(), date.Day()-offset, 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 0, days), nil
}

func (v ViewQuery) monthPeriod(now time.Time) (start, end time.Time, err error) {
	month := v.Month
	if month == "" {
		month = now.Format("2006-01")
	}
	start, err = time.ParseInLocation("2006-01", month, now.Location())
	if err != nil {
		return time.Time{}, time.Time{}, ErrViewMonth
	}
	return start, start.AddDate(0, 1, 0), nil
}

func (v ViewQuery) yearPeriod(now time.Time) (start, end time.Time, err error) {
	year := v.Year
	if year == "" {
		year = now.Format("2006")
	}
	start, err = time.ParseInLocation("2006", year, now.Location())
	if err != nil {
		return time.Time{}, time.Time{}, ErrViewYear
	}
	return start, start.AddDate(1, 0, 0), nil
}

func (v *ViewService) addEvents(ctx context.Context, query ViewQuery, start, end time.Time, result *ViewResult) {
	if v.events == nil {
		return
	}
	events, err := v.events.Events(ctx, start, end)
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

func (v *ViewService) addMeals(ctx context.Context, query ViewQuery, start, end time.Time, result *ViewResult) {
	if v.meals == nil {
		return
	}
	meals, err := v.meals.Meals(ctx, start.Format("2006-01-02"), end.AddDate(0, 0, -1).Format("2006-01-02"))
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
