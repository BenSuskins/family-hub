package dashboard

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/domain/commute"
	"github.com/bensuskins/family-hub/internal/domain/household"
	"github.com/bensuskins/family-hub/internal/domain/weather"
)

type contextFake struct {
	start, end  time.Time
	events      []Event
	trips       []commute.Event
	calendarErr error
}

func (f *contextFake) Home(context.Context) (household.Home, error) {
	lat, lon := 51.5, -0.1
	return household.Home{Timezone: "Europe/London", Latitude: &lat, Longitude: &lon}, nil
}

func (f *contextFake) Events(_ context.Context, start, end time.Time) ([]Event, error) {
	f.start, f.end = start, end
	return f.events, f.calendarErr
}

func (f *contextFake) Forecast(ctx context.Context, _ weather.Location) (weather.Forecast, error) {
	<-ctx.Done()
	return weather.Forecast{}, ctx.Err()
}

func (f *contextFake) Estimate(_ context.Context, _ commute.Home, _, _ time.Time, trips []commute.Event) (commute.Departures, error) {
	f.trips = trips
	return commute.Departures{Status: "ok", Items: []commute.Departure{}}, nil
}

func TestSnapshotReusesEventsAcrossSpringClockChange(t *testing.T) {
	now := time.Date(2026, 3, 29, 8, 0, 0, 0, time.UTC)
	midnight := time.Date(2026, 3, 29, 23, 0, 0, 0, time.UTC)
	after := midnight.Add(time.Hour)
	fixture := &contextFake{events: []Event{
		{ID: "today", StartTime: now, EndTime: &midnight},
		{ID: "both", StartTime: now, EndTime: &after},
		{ID: "tomorrow", StartTime: midnight},
	}}
	s := New(Sources{Home: fixture, Chores: &fakeSources{}, Calendar: fixture, Weather: fixture, Departures: fixture}, func() time.Time { return now })
	s.timeout = 100 * time.Millisecond
	stats, err := s.Stats(t.Context(), true)
	if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(stats.Unavailable, []string{"weather"}) {
		t.Fatalf("unexpected failure %v %+v", err, stats)
	}
	if fixture.end.Sub(fixture.start) != 47*time.Hour || len(stats.Events) != 2 || len(stats.TomorrowEvents) != 2 || stats.TomorrowEvents[0].ID != "both" || len(fixture.trips) != 2 || fixture.trips[1].ID != "both" || stats.Departures == nil {
		t.Fatalf("window %v..%v stats %+v trips %+v", fixture.start, fixture.end, stats, fixture.trips)
	}
}

func TestMissingCalendarSkipsEstimates(t *testing.T) {
	f := &contextFake{calendarErr: errors.New("calendar unreachable")}
	stats, err := New(Sources{Home: f, Chores: &fakeSources{today: []Chore{{ID: "1"}}}, Calendar: f, Departures: f}, time.Now).Stats(t.Context(), true)
	if !errors.Is(err, f.calendarErr) || !slices.Equal(stats.Unavailable, []string{"calendar", "departures"}) || stats.Departures != nil || len(stats.ChoresToday) != 1 {
		t.Fatalf("stats %+v err %v", stats, err)
	}
}

func TestDashboardSkipsUnrequestedDrivingEstimates(t *testing.T) {
	f := &contextFake{events: []Event{{ID: "today", StartTime: time.Now()}}}
	stats, err := New(Sources{Home: f, Chores: &fakeSources{}, Calendar: f, Departures: f}, time.Now).Stats(t.Context(), false)
	if err != nil || len(stats.Events) != 1 || stats.Departures != nil || f.trips != nil {
		t.Fatalf("stats %+v err %v", stats, err)
	}
}
