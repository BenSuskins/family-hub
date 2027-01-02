package commute

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"
)

var ErrUnresolvedDestination = errors.New("destination is unresolved")

type DepartureCalendar interface {
	FetchForRange(context.Context, time.Time, time.Time) ([]Event, error)
}
type DrivingProvider interface {
	DrivingSeconds(context.Context, Home, string) (int, error)
}
type DepartureService struct {
	calendar DepartureCalendar
	driving  DrivingProvider
	now      func() time.Time
}

func NewDepartureService(calendar DepartureCalendar, driving DrivingProvider, now func() time.Time) *DepartureService {
	return &DepartureService{calendar: calendar, driving: driving, now: now}
}

func (d *DepartureService) Departures(ctx context.Context, home Home) (Departures, error) {
	result := Departures{Status: "ok", Items: []Departure{}}
	location, err := time.LoadLocation(home.Timezone)
	if err != nil {
		return result, errors.New("invalid household timezone")
	}
	now := d.now()
	local := now.In(location)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	end := start.AddDate(0, 0, 1)
	events, err := d.calendar.FetchForRange(ctx, start, end)
	if err != nil {
		return result, errors.New("calendar unavailable")
	}
	return d.Estimate(ctx, home, now, end, events)
}

func (d *DepartureService) Estimate(
	ctx context.Context,
	home Home,
	now, end time.Time,
	events []Event,
) (Departures, error) {
	result := Departures{Status: "ok", Items: []Departure{}}
	counts := departureEvaluationCounts{calendarEvents: len(events)}
	defer counts.log(ctx)
	events = append([]Event(nil), events...)
	sort.SliceStable(
		events,
		func(first, second int) bool { return events[first].StartTime.Before(events[second].StartTime) },
	)
	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return Departures{}, err
		}
		if counts.skip(event, now, end) {
			continue
		}
		seconds, err := d.driving.DrivingSeconds(ctx, home, event.Location)
		if errors.Is(err, ErrUnresolvedDestination) {
			counts.skippedUnresolvedDestination++
			continue
		}
		if err != nil {
			counts.routeFailures++
			return Departures{}, err
		}
		departure := Departure{
			EventID:        event.ID,
			Title:          event.Title,
			Destination:    event.Location,
			StartTime:      event.StartTime,
			DrivingSeconds: seconds,
			FetchedAt:      now,
			LeaveAt: event.StartTime.Add(
				-time.Duration(seconds)*time.Second - time.Duration(home.ArrivalMarginMinutes)*time.Minute,
			),
		}
		result.Items = append(result.Items, departure)
		counts.estimates++
		if result.SelectedEventID == nil {
			identifier := event.ID
			result.SelectedEventID = &identifier
		}
	}
	return result, nil
}

func (d *departureEvaluationCounts) skip(event Event, now, end time.Time) bool {
	reason := destinationSkipReason(event.Location)
	switch {
	case event.AllDay:
		d.skippedAllDay++
	case !event.StartTime.After(now):
		d.skippedStarted++
	case !event.StartTime.Before(end):
		d.skippedOutsideToday++
	case reason == "missing_location":
		d.skippedMissingLocation++
	case reason == "online_location":
		d.skippedOnlineLocation++
	default:
		return false
	}
	return true
}

func (d *departureEvaluationCounts) log(ctx context.Context) {
	slog.InfoContext(ctx, "departure estimates evaluated",
		"calendar_events", d.calendarEvents,
		"estimates", d.estimates,
		"skipped_all_day", d.skippedAllDay,
		"skipped_started", d.skippedStarted,
		"skipped_outside_today", d.skippedOutsideToday,
		"skipped_missing_location", d.skippedMissingLocation,
		"skipped_online_location", d.skippedOnlineLocation,
		"skipped_unresolved_destination", d.skippedUnresolvedDestination,
		"route_failures", d.routeFailures,
	)
}

type departureEvaluationCounts struct {
	calendarEvents               int
	estimates                    int
	skippedAllDay                int
	skippedStarted               int
	skippedOutsideToday          int
	skippedMissingLocation       int
	skippedOnlineLocation        int
	skippedUnresolvedDestination int
	routeFailures                int
}

func destinationSkipReason(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "missing_location"
	}
	for _, online := range []string{"http://", "https://", "zoom", "teams.microsoft", "meet.google", "online", "virtual", "microsoft teams", "telephone", "phone call"} {
		if strings.Contains(value, online) {
			return "online_location"
		}
	}
	return ""
}
