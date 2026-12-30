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
	ErrLocation = errors.New("load household time zone")
	ErrBins     = errors.New("load bin schedule")

	errWeather     = errors.New("load weather")
	errDepartures  = errors.New("load departures")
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
	// NextBinCollections holds every bin due on the next collection day, which can be today.
	NextBinCollections []BinCollection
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
func (s *Service) Stats(ctx context.Context, includeDepartures bool) (Stats, error) {
	now := s.now()
	home, now, err := s.household(ctx, now)
	if err != nil {
		return Stats{}, err
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := midnight.AddDate(0, 0, 1)
	first := now.Format(time.DateOnly)
	result := emptyStats(now)
	reads := s.startReads(ctx, now)
	sections := sectionResults{stats: &result, attempted: 3}
	// Independent reads start together. Only driving estimates depend on
	// the calendar. Reuse the events instead of fetching every feed twice.
	var forecast func() (weather.Forecast, error)
	var departures func() (commute.Departures, error)
	configured := home.Latitude != nil && home.Longitude != nil
	if configured && s.sources.Weather != nil {
		sections.attempted++
		forecast = start(ctx, s.timeout, func(ctx context.Context) (weather.Forecast, error) {
			return s.sources.Weather.Forecast(
				ctx,
				weather.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone},
			)
		})
	}
	trips, calendarRead := s.addCalendar(ctx, &sections, midnight, tomorrow, tomorrow.AddDate(0, 0, 1))
	sourcesReady := configured && s.sources.Calendar != nil && s.sources.Departures != nil
	switch {
	case !includeDepartures || !sourcesReady:
	case calendarRead:
		sections.attempted++
		departures = start(ctx, s.timeout, func(ctx context.Context) (commute.Departures, error) {
			return s.sources.Departures.Estimate(ctx, commute.Home(home), now, tomorrow, trips)
		})
	default:
		result.Unavailable = append(result.Unavailable, "departures")
	}
	collect(&sections, "weather", errWeather, forecast, func(value weather.Forecast) { result.Weather = &value })
	collect(
		&sections,
		"departures",
		errDepartures,
		departures,
		func(value commute.Departures) { result.Departures = &value },
	)
	reads.collect(&sections, first, tomorrow.Format(time.DateOnly))
	if ctx.Err() != nil {
		return Stats{}, ctx.Err()
	}
	if len(sections.failures) == sections.attempted {
		return Stats{}, errors.Join(sections.failures...)
	}
	return result, errors.Join(sections.failures...)
}

// emptyStats uses empty lists, because clients expect a list even when a section fails.
func emptyStats(now time.Time) Stats {
	return Stats{
		HouseholdDate:          now.Format(time.DateOnly),
		Timezone:               now.Location().String(),
		ChoresToday:            []Chore{},
		ChoresOverdue:          []Chore{},
		TodayMeals:             []Meal{},
		BinCollectionsTomorrow: []BinCollection{},
		NextBinCollections:     []BinCollection{},
		Events:                 []Event{},
		TomorrowEvents:         []Event{},
	}
}

type dueChores struct{ today, overdue []Chore }

type dailyReads struct {
	chores func() (dueChores, error)
	meals  func() ([]Meal, error)
	bins   func() ([]BinCollection, error)
}

func (d dailyReads) collect(sections *sectionResults, today, tomorrow string) {
	stats := sections.stats
	collect(
		sections,
		"chores",
		ErrChores,
		d.chores,
		func(tasks dueChores) { stats.addChores(tasks.today, tasks.overdue) },
	)
	collect(sections, "meals", ErrWeeklyMeals, d.meals, func(week []Meal) { stats.addMeals(week, today) })
	collect(
		sections,
		"bins",
		ErrBins,
		d.bins,
		func(collections []BinCollection) { stats.addBins(collections, today, tomorrow) },
	)
}

func (s *Service) startReads(ctx context.Context, now time.Time) dailyReads {
	src := s.sources
	return dailyReads{
		chores: start(ctx, s.timeout, func(ctx context.Context) (dueChores, error) {
			today, overdue, err := src.Chores.Due(ctx, now)
			return dueChores{today, overdue}, err
		}),
		meals: start(ctx, s.timeout, func(ctx context.Context) ([]Meal, error) {
			if src.Meals == nil {
				return nil, nil
			}
			return src.Meals.Between(ctx, now.Format(time.DateOnly), now.AddDate(0, 0, 6).Format(time.DateOnly))
		}),
		bins: start(ctx, s.timeout, func(ctx context.Context) ([]BinCollection, error) {
			if src.Bins == nil {
				return nil, nil
			}
			return src.Bins.Collections(ctx)
		}),
	}
}

// household reads the home settings and moves now into the home's timezone.
func (s *Service) household(ctx context.Context, now time.Time) (household.Home, time.Time, error) {
	if s.sources.Home == nil {
		return household.Home{}, now, nil
	}
	home, err := start(ctx, s.timeout, s.sources.Home.Home)()
	if err != nil {
		return household.Home{}, now, fmt.Errorf("%w: %w", ErrLocation, err)
	}
	location, err := time.LoadLocation(home.Timezone)
	if err != nil || home.Timezone == "" {
		return household.Home{}, now, ErrLocation
	}
	return home, now.In(location), nil
}

// addCalendar returns today's events for the departure estimates, and whether
// the calendar could be read.
func (s *Service) addCalendar(
	ctx context.Context,
	sections *sectionResults,
	today, tomorrow, end time.Time,
) ([]commute.Event, bool) {
	if s.sources.Calendar == nil {
		return nil, false
	}
	sections.attempted++
	events, err := start(ctx, s.timeout, func(ctx context.Context) ([]Event, error) {
		return s.sources.Calendar.Events(ctx, today, end)
	})()
	if err != nil {
		sections.failed("calendar", errors.New("load calendar"), err)
		return nil, false
	}
	sections.stats.addEvents(events, tomorrow)
	return commuteEvents(sections.stats.Events), true
}

// sectionResults tracks which parts of the dashboard could not be read.
type sectionResults struct {
	stats     *Stats
	attempted int
	failures  []error
}

func (s *sectionResults) failed(section string, kind, err error) {
	s.stats.Unavailable = append(s.stats.Unavailable, section)
	s.failures = append(s.failures, fmt.Errorf("%w: %w", kind, err))
}

// collect waits for a read that was started, and skips one that was not.
func collect[T any](sections *sectionResults, section string, kind error, read func() (T, error), use func(T)) {
	if read == nil {
		return
	}
	value, err := read()
	if err != nil {
		sections.failed(section, kind, err)
		return
	}
	use(value)
}

func (s *Stats) addEvents(events []Event, tomorrow time.Time) {
	for _, event := range events {
		if event.StartTime.Before(tomorrow) {
			s.Events = append(s.Events, event)
		}
		if !event.StartTime.Before(tomorrow) || (event.EndTime != nil && event.EndTime.After(tomorrow)) {
			s.TomorrowEvents = append(s.TomorrowEvents, event)
		}
	}
}

func commuteEvents(events []Event) []commute.Event {
	var trips []commute.Event
	for _, event := range events {
		trips = append(
			trips,
			commute.Event{
				ID:        event.ID,
				Title:     event.Title,
				Location:  event.Location,
				StartTime: event.StartTime,
				AllDay:    event.AllDay,
			},
		)
	}
	return trips
}

func (s *Stats) addChores(today, overdue []Chore) {
	for _, task := range today {
		s.ChoresToday = append(s.ChoresToday, copyChore(task))
	}
	for _, task := range overdue {
		s.ChoresOverdue = append(s.ChoresOverdue, copyChore(task))
	}
}

func (s *Stats) addMeals(week []Meal, today string) {
	s.MealsThisWeek = len(week)
	for _, meal := range week {
		if meal.Date == today {
			meal.RecipeID = copyPointer(meal.RecipeID)
			s.TodayMeals = append(s.TodayMeals, meal)
		}
	}
}

func (s *Stats) addBins(collections []BinCollection, today, tomorrow string) {
	next := ""
	for _, collection := range collections {
		if collection.Date >= today && (next == "" || collection.Date < next) {
			next = collection.Date
		}
	}
	for _, collection := range collections {
		if next != "" && collection.Date == next {
			s.NextBinCollections = append(s.NextBinCollections, collection)
		}
		if collection.Date == tomorrow {
			s.BinCollectionsTomorrow = append(s.BinCollectionsTomorrow, collection)
		}
	}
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
