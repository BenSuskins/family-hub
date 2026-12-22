package dashboard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/domain/commute"
	"github.com/bensuskins/family-hub/internal/domain/household"
	"github.com/bensuskins/family-hub/internal/domain/weather"
)

var (
	ErrLocation    = errors.New("load household time zone")
	ErrBins        = errors.New("load bin schedule")
	ErrChores      = errors.New("load due chores")
	ErrWeeklyMeals = errors.New("load weekly meals")
)

type (
	BinCollection struct{ Date, Type, Name string }
	Chore         struct {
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
)

type Meal struct {
	Date, MealType               string
	RecipeID                     *string
	Name, Notes, CreatedByUserID string
	CreatedAt, UpdatedAt         time.Time
}
type HomeSource interface {
	Home(context.Context) (household.Home, error)
}
type Event struct {
	ID, Title, Description, Location string
	StartTime                        time.Time
	EndTime                          *time.Time
	AllDay                           bool
	Color                            string
	CategoryID                       *string
	CreatedByUserID                  string
	CreatedAt, UpdatedAt             time.Time
}
type CalendarSource interface {
	Events(context.Context, time.Time, time.Time) ([]Event, error)
}
type WeatherSource interface {
	Forecast(context.Context, weather.Location) (weather.Forecast, error)
}
type DepartureSource interface {
	Estimate(context.Context, commute.Home, time.Time, time.Time, []commute.Event) (commute.Departures, error)
}
type BinSource interface {
	Collections(context.Context) ([]BinCollection, error)
}
type ChoreSource interface {
	Due(context.Context, time.Time) ([]Chore, []Chore, error)
}
type MealSource interface {
	Between(context.Context, string, string) ([]Meal, error)
}
type Stats struct {
	Events, TomorrowEvents     []Event
	Weather                    *weather.Forecast
	Departures                 *commute.Departures
	HouseholdDate, Timezone    string
	Unavailable                []string
	ChoresToday, ChoresOverdue []Chore
	MealsThisWeek              int
	TodayMeals                 []Meal
	BinCollectionsTomorrow     []BinCollection
}
type Sources struct {
	Home       HomeSource
	Bins       BinSource
	Chores     ChoreSource
	Meals      MealSource
	Calendar   CalendarSource
	Weather    WeatherSource
	Departures DepartureSource
}
type Service struct {
	sources Sources
	timeout time.Duration
	now     func() time.Time
}

func New(sources Sources, now func() time.Time) *Service {
	return &Service{timeout: 2 * time.Second, sources: sources, now: now}
}

// Stats returns successful sections alongside any read errors.
// A zero Stats with an error means no snapshot is usable.
func (service *Service) Stats(ctx context.Context, includeDepartures bool) (Stats, error) {
	now := service.now()
	src := service.sources
	if !includeDepartures {
		src.Departures = nil
	}
	var home household.Home
	if src.Home != nil {
		var err error
		home, err = start(ctx, service.timeout, src.Home.Home)()
		if err != nil {
			return Stats{}, fmt.Errorf("%w: %w", ErrLocation, err)
		}
		location, err := time.LoadLocation(home.Timezone)
		if err != nil || home.Timezone == "" {
			return Stats{}, ErrLocation
		}
		now = now.In(location)
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := midnight.AddDate(0, 0, 1)
	end := tomorrow.AddDate(0, 0, 1)
	first := now.Format(time.DateOnly)
	result := Stats{
		HouseholdDate: first, Timezone: now.Location().String(),
		ChoresToday: []Chore{}, ChoresOverdue: []Chore{}, TodayMeals: []Meal{}, BinCollectionsTomorrow: []BinCollection{},
		Events: []Event{}, TomorrowEvents: []Event{},
	}
	type due struct{ today, overdue []Chore }
	chores := start(ctx, service.timeout, func(ctx context.Context) (due, error) {
		today, overdue, err := src.Chores.Due(ctx, now)
		return due{today, overdue}, err
	})
	meals := start(ctx, service.timeout, func(ctx context.Context) ([]Meal, error) {
		if src.Meals == nil {
			return nil, nil
		}
		return src.Meals.Between(ctx, first, now.AddDate(0, 0, 6).Format(time.DateOnly))
	})
	bins := start(ctx, service.timeout, func(ctx context.Context) ([]BinCollection, error) {
		if src.Bins == nil {
			return nil, nil
		}
		return src.Bins.Collections(ctx)
	})
	var failures []error
	attempted := 3
	failed := func(section string, kind, err error) {
		result.Unavailable = append(result.Unavailable, section)
		failures = append(failures, fmt.Errorf("%w: %w", kind, err))
	}
	// Independent reads start together. Only driving estimates depend on
	// the calendar. Reuse the events instead of fetching every feed twice.
	var forecast func() (weather.Forecast, error)
	var departures func() (commute.Departures, error)
	configured := home.Latitude != nil && home.Longitude != nil
	if configured && src.Weather != nil {
		attempted++
		forecast = start(ctx, service.timeout, func(ctx context.Context) (weather.Forecast, error) {
			return src.Weather.Forecast(ctx, weather.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone})
		})
	}
	if src.Calendar != nil {
		attempted++
		events, err := start(ctx, service.timeout, func(ctx context.Context) ([]Event, error) {
			return src.Calendar.Events(ctx, midnight, end)
		})()
		if err != nil {
			failed("calendar", errors.New("load calendar"), err)
			if configured && src.Departures != nil {
				result.Unavailable = append(result.Unavailable, "departures")
			}
		} else {
			var trips []commute.Event
			for _, event := range events {
				if event.StartTime.Before(tomorrow) {
					result.Events = append(result.Events, event)
					trips = append(trips, commute.Event{ID: event.ID, Title: event.Title, Location: event.Location, StartTime: event.StartTime, AllDay: event.AllDay})
				}
				if !event.StartTime.Before(tomorrow) || (event.EndTime != nil && event.EndTime.After(tomorrow)) {
					result.TomorrowEvents = append(result.TomorrowEvents, event)
				}
			}
			if configured && src.Departures != nil {
				attempted++
				departures = start(ctx, service.timeout, func(ctx context.Context) (commute.Departures, error) {
					return src.Departures.Estimate(ctx, commute.Home(home), now, tomorrow, trips)
				})
			}
		}
	}
	if forecast != nil {
		if value, err := forecast(); err != nil {
			failed("weather", errors.New("load weather"), err)
		} else {
			result.Weather = &value
		}
	}
	if departures != nil {
		if value, err := departures(); err != nil {
			failed("departures", errors.New("load departures"), err)
		} else {
			result.Departures = &value
		}
	}
	if tasks, err := chores(); err != nil {
		failed("chores", ErrChores, err)
	} else {
		for _, task := range tasks.today {
			result.ChoresToday = append(result.ChoresToday, copyChore(task))
		}
		for _, task := range tasks.overdue {
			result.ChoresOverdue = append(result.ChoresOverdue, copyChore(task))
		}
	}
	if week, err := meals(); err != nil {
		failed("meals", ErrWeeklyMeals, err)
	} else {
		result.MealsThisWeek = len(week)
		for _, meal := range week {
			if meal.Date == first {
				meal.RecipeID = copyPointer(meal.RecipeID)
				result.TodayMeals = append(result.TodayMeals, meal)
			}
		}
	}
	if collections, err := bins(); err != nil {
		failed("bins", ErrBins, err)
	} else {
		tomorrowKey := tomorrow.Format(time.DateOnly)
		for _, collection := range collections {
			if collection.Date == tomorrowKey {
				result.BinCollectionsTomorrow = append(result.BinCollectionsTomorrow, collection)
			}
		}
	}
	if ctx.Err() != nil {
		return Stats{}, ctx.Err()
	}
	if len(failures) == attempted {
		return Stats{}, errors.Join(failures...)
	}
	return result, errors.Join(failures...)
}

func copyPointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func copyChore(chore Chore) Chore {
	chore.CategoryID = copyPointer(chore.CategoryID)
	chore.AssignedToUserID = copyPointer(chore.AssignedToUserID)
	if chore.EligibleAssignees != nil {
		chore.EligibleAssignees = append([]string{}, chore.EligibleAssignees...)
	}
	chore.DueDate = copyPointer(chore.DueDate)
	chore.DueTime = copyPointer(chore.DueTime)
	chore.SeriesID = copyPointer(chore.SeriesID)
	chore.RecurrenceUntil = copyPointer(chore.RecurrenceUntil)
	chore.RecurrenceCount = copyPointer(chore.RecurrenceCount)
	chore.ResolvedAt = copyPointer(chore.ResolvedAt)
	chore.ResolvedByUserID = copyPointer(chore.ResolvedByUserID)
	chore.CompletedAt = copyPointer(chore.CompletedAt)
	chore.CompletedByUserID = copyPointer(chore.CompletedByUserID)
	return chore
}
