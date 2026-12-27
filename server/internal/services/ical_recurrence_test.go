package services

import (
	"slices"
	"strings"
	"testing"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
)

func parseFeed(t *testing.T, start, end string, events ...string) []calendarapp.Event {
	t.Helper()
	period := make([]time.Time, 2)
	for index, date := range []string{start, end} {
		value, err := time.Parse(time.DateOnly, date)
		if err != nil {
			t.Fatal(err)
		}
		period[index] = value
	}
	var feed strings.Builder
	feed.WriteString("BEGIN:VCALENDAR\nVERSION:2.0\n")
	for _, event := range events {
		feed.WriteString("BEGIN:VEVENT\nUID:event\nSUMMARY:Event\n" + event + "\nEND:VEVENT\n")
	}
	feed.WriteString("END:VCALENDAR\n")
	parsed, err := NewICalAdapter(nil).Parse(strings.ReplaceAll(feed.String(), "\n", "\r\n"), "feed", "teal", period[0], period[1])
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

const london = "DTSTART;TZID=Europe/London:"

type recurrenceCase struct {
	start, end string
	events     []string
	want       []string
}

func checkRecurrence(t *testing.T, tests map[string]recurrenceCase) {
	t.Helper()
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			identifiers := map[string]bool{}
			for _, event := range parseFeed(t, test.start, test.end, test.events...) {
				got = append(got, event.StartTime.UTC().Format(time.RFC3339))
				identifiers[event.ID] = true
			}
			slices.Sort(got)
			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
			if len(identifiers) != len(got) {
				t.Fatalf("IDs are not unique: %v", identifiers)
			}
		})
	}
}

func TestParseRepeatsEvents(t *testing.T) {
	checkRecurrence(t, map[string]recurrenceCase{
		"yearly birthday": {
			"2026-01-01", "2027-01-01",
			[]string{"DTSTART;VALUE=DATE:19900314\nDTEND;VALUE=DATE:19900315\nRRULE:FREQ=YEARLY"},
			[]string{"2026-03-14T00:00:00Z"},
		},
		"local time is kept when the clocks change": {
			"2026-03-23", "2026-04-06",
			[]string{london + "20260105T180000\nRRULE:FREQ=WEEKLY;BYDAY=MO"},
			[]string{"2026-03-23T18:00:00Z", "2026-03-30T17:00:00Z"},
		},
		"count includes the first": {
			"2026-01-01", "2027-01-01",
			[]string{"DTSTART:20260105T090000Z\nRRULE:FREQ=DAILY;COUNT=2"},
			[]string{"2026-01-05T09:00:00Z", "2026-01-06T09:00:00Z"},
		},
		"count ends before the period": {
			"2026-02-01", "2027-01-01",
			[]string{"DTSTART:20260105T090000Z\nRRULE:FREQ=DAILY;COUNT=2"},
			nil,
		},
		"a last date is included": {
			"2026-01-01", "2027-01-01",
			[]string{london + "20260105T090000\nRRULE:FREQ=DAILY;UNTIL=20260106"},
			[]string{"2026-01-05T09:00:00Z", "2026-01-06T09:00:00Z"},
		},
		"an occurrence that starts before the period": {
			"2026-06-10", "2026-06-11",
			[]string{"DTSTART;VALUE=DATE:20250608\nDTEND;VALUE=DATE:20250612\nRRULE:FREQ=YEARLY"},
			[]string{"2026-06-08T00:00:00Z"},
		},
		"an unusable rule shows the first occurrence": {
			"2026-01-01", "2027-01-01",
			[]string{"DTSTART:20260105T090000Z\nRRULE:FREQ=SOMETIMES"},
			[]string{"2026-01-05T09:00:00Z"},
		},
		"a rule that repeats every second shows the first occurrence": {
			"2026-01-01", "2027-01-01",
			[]string{"DTSTART:20260105T090000Z\nRRULE:FREQ=SECONDLY"},
			[]string{"2026-01-05T09:00:00Z"},
		},
	})
}

func TestParseAppliesRecurrenceExceptions(t *testing.T) {
	checkRecurrence(t, map[string]recurrenceCase{
		"removed and added dates": {
			"2026-06-01", "2026-07-01",
			[]string{london + "20260601T090000\nRRULE:FREQ=WEEKLY;COUNT=3\nEXDATE;TZID=Europe/London:20260608T090000\nRDATE;TZID=Europe/London:20260610T090000"},
			[]string{"2026-06-01T08:00:00Z", "2026-06-10T08:00:00Z", "2026-06-15T08:00:00Z"},
		},
		"moved and cancelled occurrences": {
			"2026-06-01", "2026-07-01",
			[]string{
				london + "20260601T090000\nRRULE:FREQ=WEEKLY;COUNT=3",
				"RECURRENCE-ID;TZID=Europe/London:20260608T090000\n" + london + "20260609T100000",
				"RECURRENCE-ID;TZID=Europe/London:20260615T090000\nSTATUS:CANCELLED\n" + london + "20260615T090000",
			},
			[]string{"2026-06-01T08:00:00Z", "2026-06-09T09:00:00Z"},
		},
		"moved all-day occurrence": {
			"2026-06-01", "2026-07-01",
			[]string{
				"DTSTART;VALUE=DATE:20260601\nRRULE:FREQ=WEEKLY;COUNT=2\nEXDATE;VALUE=DATE:20260601",
				"RECURRENCE-ID;VALUE=DATE:20260608\nDTSTART;VALUE=DATE:20260609",
			},
			[]string{"2026-06-09T00:00:00Z"},
		},
	})
}

func TestParseKeepsOccurrenceLengthAndID(t *testing.T) {
	const event = "DTSTART;VALUE=DATE:20250608\nDTEND;VALUE=DATE:20250612\nRRULE:FREQ=YEARLY"
	year := parseFeed(t, "2026-01-01", "2027-01-01", event)
	day := parseFeed(t, "2026-06-09", "2026-06-10", event)
	if len(year) != 1 || len(day) != 1 || year[0].ID != day[0].ID {
		t.Fatalf("year=%+v day=%+v", year, day)
	}
	if got := year[0].EndTime.Format(time.DateOnly); got != "2026-06-12" || !year[0].AllDay || year[0].Color != "teal" {
		t.Fatalf("got %+v", year[0])
	}
}

func TestParseKeepsSingleEventIDs(t *testing.T) {
	events := parseFeed(t, "2026-01-01", "2027-01-01", "DTSTART:20260105T090000Z")
	if len(events) != 1 || events[0].ID != "feed-event" {
		t.Fatalf("got %+v", events)
	}
}
