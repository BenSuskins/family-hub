package ical

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	ical "github.com/arran4/golang-ical"
	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

type ICalAdapter struct{ client *http.Client }

func NewICalAdapter(client *http.Client) *ICalAdapter {
	if client == nil {
		client = safehttp.NewClient(10 * time.Second)
	}
	return &ICalAdapter{client: client}
}

const maxICalBodyBytes = 10 * 1024 * 1024

func (fetcher *ICalAdapter) Fetch(ctx context.Context, rawURL string) (string, error) {
	if err := safehttp.ValidateExternalURL(ctx, rawURL); err != nil {
		return "", fmt.Errorf("blocked URL: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("http get: %w", err)
	}
	resp, err := fetcher.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("http get: %w", err)
	}
	defer cleanup.Close(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxICalBodyBytes))
	if err != nil {
		return "", fmt.Errorf("reading body: %w", err)
	}
	return string(data), nil
}

// Parse returns the feed's events, with repeating events worked out for the
// period from start to end. Other events are returned whatever their dates.
func (fetcher *ICalAdapter) Parse(data string, subscriptionID string, subscriptionColor string, start, end time.Time) ([]calendarapp.Event, error) {
	cal, err := ical.ParseCalendar(strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parsing ical: %w", err)
	}

	sources := cal.Events()
	replaced := replacedOccurrences(sources)
	var events []calendarapp.Event
	for _, source := range sources {
		event, err := convertICalEvent(source, subscriptionID, subscriptionColor)
		if err != nil {
			slog.Debug("skipping ical event", "error", err)
			continue
		}
		events = append(events, expandICalEvent(source, event, replaced, start, end)...)
	}
	return events, nil
}

func eventPropertyValue(event *ical.VEvent, property ical.ComponentProperty, fallback string) string {
	if prop := event.GetProperty(property); prop != nil {
		return prop.Value
	}
	return fallback
}

func convertICalEvent(event *ical.VEvent, subscriptionID string, subscriptionColor string) (calendarapp.Event, error) {
	uid := subscriptionID + "-" + eventUID(event)
	title := eventPropertyValue(event, ical.ComponentPropertySummary, "(No title)")
	description := eventPropertyValue(event, ical.ComponentPropertyDescription, "")
	location := eventPropertyValue(event, ical.ComponentPropertyLocation, "")

	dtStartProp := event.GetProperty(ical.ComponentPropertyDtStart)
	if dtStartProp == nil {
		return calendarapp.Event{}, fmt.Errorf("missing DTSTART for event %q", title)
	}

	allDay := isAllDayProperty(dtStartProp)

	startAt, endAt := event.GetStartAt, event.GetEndAt
	if allDay {
		startAt, endAt = event.GetAllDayStartAt, event.GetAllDayEndAt
	}
	startTime, err := startAt()
	if err != nil {
		return calendarapp.Event{}, fmt.Errorf("parsing DTSTART for event %q: %w", title, err)
	}

	var endTime *time.Time
	if end, err := endAt(); err == nil {
		endTime = &end
	}

	return calendarapp.Event{
		ID:          uid,
		Title:       title,
		Description: description,
		Location:    location,
		StartTime:   startTime,
		EndTime:     endTime,
		AllDay:      allDay,
		Color:       subscriptionColor,
	}, nil
}

func isAllDayProperty(prop *ical.IANAProperty) bool {
	for _, values := range prop.ICalParameters {
		for _, v := range values {
			if strings.EqualFold(v, "DATE") {
				return true
			}
		}
	}
	// Fallback: date-only values have exactly 8 chars (YYYYMMDD)
	return len(strings.TrimSpace(prop.Value)) == 8
}
