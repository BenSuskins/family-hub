package commute_test

import (
	"context"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/commute"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type calendarFake struct{ events []commute.Event }

func (calendar calendarFake) FetchForRange(context.Context, time.Time, time.Time) ([]commute.Event, error) {
	return calendar.events, nil
}

type drivingFake struct{ calls int }

func (driving *drivingFake) DrivingSeconds(_ context.Context, _ commute.Home, _ string) (int, error) {
	driving.calls++
	return 600, nil
}

func TestDeparturesSkipsOnlineEventsAndAppliesArrivalMargin(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	calendar := calendarFake{events: []commute.Event{{ID: "office", Location: "Office", StartTime: now.Add(2 * time.Hour)}, {ID: "online", Location: "https://example.com", StartTime: now.Add(time.Hour)}}}
	driving := &drivingFake{}
	service := commute.NewDepartureService(calendar, driving, func() time.Time { return now })
	result, err := service.Departures(context.Background(), commute.Home{Timezone: "UTC", ArrivalMarginMinutes: 5})
	if err != nil || driving.calls != 1 || len(result.Items) != 1 || result.Items[0].EventID != "office" || !result.Items[0].LeaveAt.Equal(now.Add(105*time.Minute)) {
		t.Fatalf("departures: %+v, calls %d, error %v", result, driving.calls, err)
	}
	if calendar.events[0].ID != "office" {
		t.Fatal("operation mutated the calendar events")
	}
}

type addressOnlyDriving struct{}

func (addressOnlyDriving) DrivingSeconds(_ context.Context, _ commute.Home, destination string) (int, error) {
	if destination == "School" {
		return 0, commute.ErrUnresolvedDestination
	}
	return 1200, nil
}

func TestDeparturesSelectStartTimeAndSubtractMargin(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	events := []commute.Event{
		{ID: "all-day", AllDay: true, Location: "10 Main Street", StartTime: now.Add(time.Hour)},
		{ID: "online", Location: "https://zoom.us/meeting", StartTime: now.Add(time.Hour)},
		{ID: "vague", Location: "School", StartTime: now.Add(time.Hour)},
		{ID: "later", Title: "Later", Location: "20 Main Street", StartTime: now.Add(2 * time.Hour)},
		{ID: "next", Title: "Next", Location: "10 Main Street", StartTime: now.Add(90 * time.Minute)},
		{ID: "started", Location: "10 Main Street", StartTime: now.Add(-time.Minute)},
	}
	latitude, longitude := 51.8, 0.7
	service := commute.NewDepartureService(calendarFake{events}, addressOnlyDriving{}, func() time.Time { return now })
	result, err := service.Departures(context.Background(), commute.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London", ArrivalMarginMinutes: 10})
	if err != nil {
		t.Fatal(err)
	}
	if result.SelectedEventID == nil || *result.SelectedEventID != "next" || len(result.Items) != 2 {
		t.Fatalf("unexpected departures: %+v", result)
	}
	if !result.Items[0].LeaveAt.Equal(time.Date(2026, 10, 18, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("wrong leave time: %s", result.Items[0].LeaveAt)
	}
}

func TestDeparturesRespectLocalDayAcrossClockChanges(t *testing.T) {
	latitude, longitude := 51.8, 0.7
	for _, date := range []string{"2026-03-29T22:30:00Z", "2026-10-25T23:30:00Z"} {
		now, err := time.Parse(time.RFC3339, date)
		if err != nil {
			t.Fatal(err)
		}
		local := assert.Must(time.LoadLocation("Europe/London"))(t)
		day := now.In(local)
		end := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, local)
		events := []commute.Event{{ID: "today", Location: "10 High Street", StartTime: now.Add(10 * time.Minute)}, {ID: "tomorrow", Location: "10 High Street", StartTime: end.Add(time.Minute)}}
		service := commute.NewDepartureService(calendarFake{events}, addressOnlyDriving{}, func() time.Time { return now })
		result, err := service.Departures(context.Background(), commute.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"})
		if err != nil || len(result.Items) != 1 || result.Items[0].EventID != "today" {
			t.Fatalf("%s: %+v %v", date, result, err)
		}
	}
}
