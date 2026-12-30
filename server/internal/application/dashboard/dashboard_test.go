package dashboard

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/domain/household"
)

type fakeSources struct {
	mu             sync.Mutex
	calls          []string
	location       *time.Location
	collections    []BinCollection
	today, overdue []Chore
	week           []Meal
	errAt          string
	from, to       string
	dueAt          time.Time
}

func (f *fakeSources) fail(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	if f.errAt == name || (f.errAt == "all sections" && name != "location") {
		return errors.New(name)
	}
	return nil
}

func (f *fakeSources) Home(context.Context) (household.Home, error) {
	return household.Home{Timezone: f.location.String()}, f.fail("location")
}

func (f *fakeSources) Collections(context.Context) ([]BinCollection, error) {
	return f.collections, f.fail("bins")
}

func (f *fakeSources) Due(_ context.Context, now time.Time) ([]Chore, []Chore, error) {
	f.dueAt = now
	return f.today, f.overdue, f.fail("chores")
}

func (f *fakeSources) Between(_ context.Context, from, to string) ([]Meal, error) {
	f.from, f.to = from, to
	return f.week, f.fail("week")
}

func TestDashboardUsesOneHouseholdDate(t *testing.T) {
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 3, 31, 23, 30, 0, 0, time.UTC)
	fake := &fakeSources{location: location, collections: []BinCollection{{Date: "2024-04-02", Name: "Food"}, {Date: "2024-04-01", Name: "Other"}}, today: []Chore{{ID: "chore"}}, week: []Meal{{Date: "2024-04-02", Name: "Lunch"}}}
	result, err := New(Sources{Home: fake, Bins: fake, Chores: fake, Meals: fake}, func() time.Time { return now }).Stats(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(fake.calls)
	if !reflect.DeepEqual(fake.calls, []string{"bins", "chores", "location", "week"}) {
		t.Fatalf("calls: %v", fake.calls)
	}
	if fake.from != "2024-04-01" || fake.to != "2024-04-07" || !fake.dueAt.Equal(now) || fake.dueAt.Location().String() != location.String() {
		t.Fatalf("meal dates %s %s, chores at %s", fake.from, fake.to, fake.dueAt)
	}
	if len(result.BinCollectionsTomorrow) != 1 || result.BinCollectionsTomorrow[0].Name != "Food" || len(result.ChoresToday) != 1 || result.MealsThisWeek != 1 {
		t.Fatalf("stats: %+v", result)
	}
	if result.ChoresOverdue == nil || result.TodayMeals == nil {
		t.Fatal("empty output is nil")
	}
}

func TestDashboardIsolatesFailures(t *testing.T) {
	tests := []struct {
		name    string
		target  error
		section string
	}{
		{"location", ErrLocation, ""},
		{"bins", ErrBins, "bins"},
		{"chores", ErrChores, "chores"},
		{"week", ErrWeeklyMeals, "meals"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeSources{location: time.UTC, errAt: test.name}
			stats, err := New(Sources{Home: fake, Bins: fake, Chores: fake, Meals: fake}, time.Now).Stats(context.Background(), true)
			if !errors.Is(err, test.target) {
				t.Fatalf("error %v, want %v", err, test.target)
			}
			if test.section == "" {
				if len(fake.calls) != 1 {
					t.Fatal(fake.calls)
				}
			} else if !slices.Equal(stats.Unavailable, []string{test.section}) || len(fake.calls) != 4 {
				t.Fatalf("unavailable %v, calls %v", stats.Unavailable, fake.calls)
			}
		})
	}
}

func TestDashboardCopiesMutableValues(t *testing.T) {
	identifier := "person"
	recipe := "recipe"
	date := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	fake := &fakeSources{today: []Chore{{AssignedToUserID: &identifier, DueDate: &date, EligibleAssignees: []string{"person"}}}, week: []Meal{{Date: date.Format(time.DateOnly), RecipeID: &recipe}}}
	result, err := New(Sources{Chores: fake, Meals: fake}, func() time.Time { return date }).Stats(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	*result.ChoresToday[0].AssignedToUserID = "other"
	*result.ChoresToday[0].DueDate = result.ChoresToday[0].DueDate.Add(time.Hour)
	result.ChoresToday[0].EligibleAssignees[0] = "other"
	*result.TodayMeals[0].RecipeID = "other"
	if identifier != "person" || date.Hour() != 0 || fake.today[0].EligibleAssignees[0] != "person" || recipe != "recipe" {
		t.Fatal("dashboard exposed source state")
	}
}

func TestDashboardFindsTheNextBinDay(t *testing.T) {
	now := time.Date(2024, 4, 3, 9, 0, 0, 0, time.UTC)
	schedule := []BinCollection{
		{Date: "2024-04-17", Name: "Food"},
		{Date: "2024-04-02", Name: "Missed"},
		{Date: "2024-04-10", Name: "Food"},
		{Date: "2024-04-10", Name: "Garden"},
	}
	fake := &fakeSources{collections: schedule}
	result, err := New(Sources{Bins: fake, Chores: fake}, func() time.Time { return now }).Stats(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.NextBinCollections, schedule[2:]) {
		t.Fatalf("next collections: %+v", result.NextBinCollections)
	}
}

func TestDashboardWithoutOptionalSourcesReturnsEmptyLists(t *testing.T) {
	fake := &fakeSources{}
	result, err := New(Sources{Chores: fake}, time.Now).Stats(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fake.calls, []string{"chores"}) {
		t.Fatalf("calls: %v", fake.calls)
	}
	if result.ChoresToday == nil || result.ChoresOverdue == nil || result.TodayMeals == nil || result.BinCollectionsTomorrow == nil {
		t.Fatal("expected non-nil lists")
	}
}

func TestDashboardUsesHouseholdWeek(t *testing.T) {
	for _, test := range []struct{ zone, instant, first, last string }{
		{"Europe/London", "2024-03-31T23:30:00Z", "2024-04-01", "2024-04-07"},
		{"America/New_York", "2024-11-03T03:30:00Z", "2024-11-02", "2024-11-08"},
		{"Asia/Kathmandu", "2024-12-31T18:15:00Z", "2025-01-01", "2025-01-07"},
	} {
		t.Run(test.zone, func(t *testing.T) {
			location, err := time.LoadLocation(test.zone)
			if err != nil {
				t.Fatal(err)
			}
			now, err := time.Parse(time.RFC3339, test.instant)
			if err != nil {
				t.Fatal(err)
			}
			fake := &fakeSources{location: location, week: []Meal{
				{Date: test.first, Name: "Breakfast"}, {Date: test.first, Name: "Dinner"}, {Date: test.last, Name: "Lunch"},
			}}
			stats, err := New(Sources{Home: fake, Bins: fake, Chores: fake, Meals: fake}, func() time.Time { return now }).Stats(context.Background(), true)
			if err != nil {
				t.Fatal(err)
			}
			if fake.from != test.first || fake.to != test.last || stats.MealsThisWeek != 3 || !reflect.DeepEqual(stats.TodayMeals, fake.week[:2]) {
				t.Fatalf("range %s to %s, count %d, today %+v", fake.from, fake.to, stats.MealsThisWeek, stats.TodayMeals)
			}
		})
	}
}

type blockedBins struct{ released chan struct{} }

func (b blockedBins) Collections(ctx context.Context) ([]BinCollection, error) {
	<-ctx.Done()
	close(b.released)
	return nil, ctx.Err()
}

func TestSlowBinsPreserveOtherSections(t *testing.T) {
	f := &fakeSources{location: time.UTC, today: []Chore{{ID: "1"}}, week: []Meal{{Name: "Soup"}}}
	bins := blockedBins{make(chan struct{})}
	s := New(Sources{Home: f, Bins: bins, Chores: f, Meals: f}, time.Now)
	s.timeout = 100 * time.Millisecond
	stats, err := s.Stats(t.Context(), true)
	if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(stats.Unavailable, []string{"bins"}) || len(stats.ChoresToday) != 1 || stats.MealsThisWeek != 1 {
		t.Fatalf("%+v %v", stats, err)
	}
	select {
	case <-bins.released:
	case <-time.After(time.Second):
		t.Fatal("bins never cancelled")
	}
}

func TestConcurrentReadsAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan struct{}, 2)
	read := func(ctx context.Context) (int, error) { ready <- struct{}{}; <-ctx.Done(); return 0, ctx.Err() }
	first, second := start(ctx, time.Second, read), start(ctx, time.Second, read)
	for range 2 {
		select {
		case <-ready:
		case <-time.After(time.Second):
			t.Fatal("reads did not start")
		}
	}
	cancel()
	for _, await := range []func() (int, error){first, second} {
		if _, err := await(); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestReadPanicIsContained(t *testing.T) {
	_, err := start(t.Context(), time.Second, func(context.Context) (int, error) { panic("adapter") })()
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDashboardRejectsTotalFailure(t *testing.T) {
	f := &fakeSources{location: time.UTC, errAt: "all sections"}
	stats, err := New(Sources{Home: f, Bins: f, Chores: f, Meals: f}, time.Now).Stats(t.Context(), true)
	if !errors.Is(err, ErrChores) || !errors.Is(err, ErrBins) || !errors.Is(err, ErrWeeklyMeals) || stats.HouseholdDate != "" {
		t.Fatalf("got %+v, %v", stats, err)
	}
}
