package ical

import (
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	ical "github.com/arran4/golang-ical"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/teambition/rrule-go"
)

// occurrenceKey identifies one occurrence of a repeating event.
type occurrenceKey struct {
	uid   string
	start int64
}

// replacedOccurrences finds the occurrences that a feed moves, edits or cancels
// with a separate event. The repeating event must leave those out.
func replacedOccurrences(events []*ical.VEvent) map[occurrenceKey]bool {
	replaced := make(map[occurrenceKey]bool)
	for _, event := range events {
		if original, err := event.GetRecurrenceID(); err == nil {
			replaced[occurrenceKey{eventUID(event), original.Unix()}] = true
		}
	}
	return replaced
}

func eventUID(event *ical.VEvent) string {
	return eventPropertyValue(event, ical.ComponentPropertyUniqueId, "unknown")
}

// expandICalEvent returns the event's occurrences that may overlap the period
// from start to end. An event that does not repeat is returned as it is.
func expandICalEvent(
	source *ical.VEvent,
	event calendarapp.Event,
	replaced map[occurrenceKey]bool,
	start, end time.Time,
) []calendarapp.Event {
	if original, err := source.GetRecurrenceID(); err == nil {
		if strings.EqualFold(
			eventPropertyValue(source, ical.ComponentPropertyStatus, ""),
			string(ical.ObjectStatusCancelled),
		) {
			return nil
		}
		event.ID = occurrenceID(event.ID, original)
		return []calendarapp.Event{event}
	}
	if source.GetProperty(ical.ComponentPropertyRrule) == nil &&
		source.GetProperty(ical.ComponentPropertyRdate) == nil {
		return []calendarapp.Event{event}
	}
	starts, err := occurrenceStarts(source, event, start, end)
	if err != nil {
		slog.Debug("showing only the first occurrence of an ical event", "error", err)
		return []calendarapp.Event{event}
	}
	uid := eventUID(source)
	occurrences := make([]calendarapp.Event, 0, len(starts))
	for _, occurrenceStart := range starts {
		if !replaced[occurrenceKey{uid, occurrenceStart.Unix()}] {
			occurrences = append(occurrences, occurrenceAt(event, occurrenceStart))
		}
	}
	return occurrences
}

func occurrenceStarts(source *ical.VEvent, event calendarapp.Event, start, end time.Time) ([]time.Time, error) {
	set := &rrule.Set{}
	// A feed's first occurrence counts even when it does not match its rule.
	set.RDate(event.StartTime)
	for _, property := range source.GetProperties(ical.ComponentPropertyRrule) {
		rule, err := recurrenceRule(property.Value, event, end)
		if err != nil {
			return nil, err
		}
		set.RRule(rule)
	}
	added, err := source.GetRDates()
	if err != nil {
		return nil, fmt.Errorf("parsing RDATE: %w", err)
	}
	for _, date := range added {
		set.RDate(date)
	}
	excluded, err := source.GetExDates()
	if err != nil {
		return nil, fmt.Errorf("parsing EXDATE: %w", err)
	}
	for _, date := range excluded {
		set.ExDate(date)
	}
	earliest := start
	if event.EndTime != nil && event.EndTime.After(event.StartTime) {
		// An occurrence that starts before the period can still reach into it.
		earliest = start.Add(event.StartTime.Sub(*event.EndTime)).AddDate(0, 0, -1)
	}
	return set.Between(earliest, end, true), nil
}

func recurrenceRule(value string, event calendarapp.Event, end time.Time) (*rrule.RRule, error) {
	location := event.StartTime.Location()
	option, err := rrule.StrToROptionInLocation(value, location)
	if err != nil {
		return nil, fmt.Errorf("parsing RRULE %q: %w", value, err)
	}
	if option.Freq == rrule.MINUTELY || option.Freq == rrule.SECONDLY {
		return nil, fmt.Errorf("RRULE %q repeats too often for a family calendar", value)
	}
	option.Dtstart = event.StartTime
	if untilIsDate(value) {
		// The last date is included, whatever time the event starts.
		until := option.Until
		option.Until = time.Date(until.Year(), until.Month(), until.Day(), 23, 59, 59, 0, location)
	}
	// Stopping at the period keeps endless rules cheap.
	if option.Until.IsZero() || option.Until.After(end) {
		option.Until = end
	}
	rule, err := rrule.NewRRule(*option)
	if err != nil {
		return nil, fmt.Errorf("reading RRULE %q: %w", value, err)
	}
	return rule, nil
}

func untilIsDate(rule string) bool {
	for part := range strings.SplitSeq(strings.ToUpper(rule), ";") {
		if until, found := strings.CutPrefix(part, "UNTIL="); found {
			return len(until) == len("20060102")
		}
	}
	return false
}

func occurrenceAt(event calendarapp.Event, start time.Time) calendarapp.Event {
	occurrence := event
	occurrence.ID = occurrenceID(event.ID, start)
	occurrence.StartTime = start
	if event.EndTime == nil {
		return occurrence
	}
	length := event.EndTime.Sub(event.StartTime)
	end := start.Add(length)
	if event.AllDay {
		// Count days, because a day is not 24 hours long when the clocks change.
		end = start.AddDate(0, 0, int(math.Round(length.Hours()/24)))
	}
	occurrence.EndTime = &end
	return occurrence
}

// occurrenceID keeps IDs unique, and the same for every period that is read.
func occurrenceID(eventID string, start time.Time) string {
	return eventID + "-" + start.UTC().Format("20060102T150405Z")
}
