package features

import (
	"context"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
)

type DepartureCalendar struct{ calendar *calendarapp.Service }

func NewDepartureCalendar(calendar *calendarapp.Service) *DepartureCalendar {
	return &DepartureCalendar{calendar}
}

func (d *DepartureCalendar) FetchForRange(ctx context.Context, start, end time.Time) ([]commuteapp.Event, error) {
	events, err := d.calendar.Events(ctx, start, end)
	if err != nil {
		return nil, err
	}
	if events == nil {
		return nil, nil
	}
	result := make([]commuteapp.Event, len(events))
	for index, event := range events {
		result[index] = commuteapp.Event{
			ID:        event.ID,
			Title:     event.Title,
			Location:  event.Location,
			StartTime: event.StartTime,
			AllDay:    event.AllDay,
		}
	}
	return result, nil
}
