package goals_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	goals "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func london(t *testing.T) *time.Location {
	t.Helper()
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	return location
}

func TestBounds(t *testing.T) {
	tests := []struct {
		cadence         goals.Cadence
		day, start, end string
	}{
		{goals.Weekly, "2026-12-21", "2026-12-21", "2026-12-28"},
		{goals.Weekly, "2026-12-27", "2026-12-21", "2026-12-28"},
		{goals.Weekly, "2027-01-01", "2026-12-28", "2027-01-04"},
		{goals.Monthly, "2028-02-29", "2028-02-01", "2028-03-01"},
		{goals.Monthly, "2026-12-31", "2026-12-01", "2027-01-01"},
		{goals.Annual, "2028-12-31", "2028-01-01", "2029-01-01"},
	}
	for _, test := range tests {
		t.Run(string(test.cadence)+" "+test.day, func(t *testing.T) {
			day := assert.Must(time.Parse("2006-01-02", test.day))(t)
			start, end := goals.Bounds(test.cadence, day)
			if goals.FormatDay(start) != test.start || goals.FormatDay(end) != test.end {
				t.Fatalf("got %s to %s", goals.FormatDay(start), goals.FormatDay(end))
			}
		})
	}
}

func TestPeriodGraceWindowFollowsLocalMidnight(t *testing.T) {
	location := london(t)
	// The clocks go forward on Sunday 28 March 2027, the last day of this week.
	period := goals.Period{Start: "2027-03-22", End: "2027-03-29"}
	if got := period.ClosesAt(location); !got.Equal(time.Date(2027, 3, 31, 0, 0, 0, 0, location)) {
		t.Fatalf("closes at %s", got)
	}
	tests := []struct {
		at            time.Time
		open, current bool
	}{
		{time.Date(2027, 3, 21, 23, 59, 0, 0, location), false, false},
		{time.Date(2027, 3, 22, 0, 0, 0, 0, location), true, true},
		{time.Date(2027, 3, 28, 23, 59, 0, 0, location), true, true},
		{time.Date(2027, 3, 29, 0, 0, 0, 0, location), true, false},
		{time.Date(2027, 3, 30, 23, 59, 0, 0, location), true, false},
		{time.Date(2027, 3, 31, 0, 0, 0, 0, location), false, false},
	}
	for _, test := range tests {
		if period.Open(test.at, location) != test.open || period.Current(test.at, location) != test.current {
			t.Errorf("%s: open %v current %v", test.at, period.Open(test.at, location), period.Current(test.at, location))
		}
	}
}

func entries(amounts ...float64) []goals.Entry {
	result := []goals.Entry{}
	for index, amount := range amounts {
		result = append(result, goals.Entry{ID: fmt.Sprint(index), Amount: amount})
	}
	return result
}

func TestRecalculate(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		measure       goals.Measure
		start, target float64
		entries       []goals.Entry
		progress      float64
		fraction      float64
		state         goals.State
	}{
		{"count below target", goals.Count, 0, 3, entries(1, 1), 2, 2.0 / 3, goals.Active},
		{"count past target", goals.Count, 0, 3, entries(2, 2), 4, 1, goals.Completed},
		{"decimal sum", goals.Count, 0, .3, entries(.1, .2), .3, 1, goals.Completed},
		{"no value yet", goals.Value, 80, 75, nil, 80, 0, goals.Active},
		{"decreasing value", goals.Value, 80, 75, entries(79, 77.5), 77.5, .5, goals.Active},
		{"decreasing value reached", goals.Value, 80, 75, entries(76, 74.8), 74.8, 1, goals.Completed},
		{"value moved the wrong way", goals.Value, 2000, 5000, entries(1500), 1500, 0, goals.Active},
		{"latest value counts", goals.Value, 0, 10, entries(10, 9), 9, .9, goals.Active},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			period := goals.Period{Target: test.target, StartValue: test.start, State: goals.Active, Entries: test.entries}.Recalculate(test.measure, now)
			if period.Progress != test.progress || math.Abs(period.Fraction()-test.fraction) > 1e-9 || period.State != test.state {
				t.Fatalf("got %v %v %s", period.Progress, period.Fraction(), period.State)
			}
			if (period.CompletedAt != nil) != (test.state == goals.Completed) {
				t.Fatalf("completed at %v", period.CompletedAt)
			}
		})
	}
}

func TestRecalculateKeepsTheFirstCompletionAndReopensOnUndo(t *testing.T) {
	first := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	period := goals.Period{Target: 1, State: goals.Active, Entries: entries(1)}.Recalculate(goals.Count, first)
	period.Entries = entries(1, 1)
	period = period.Recalculate(goals.Count, first.Add(time.Hour))
	if !period.CompletedAt.Equal(first) {
		t.Fatalf("completion moved to %s", period.CompletedAt)
	}
	period.Entries = nil
	period = period.Recalculate(goals.Count, first.Add(time.Hour))
	if period.State != goals.Active || period.CompletedAt != nil {
		t.Fatalf("undo left %s %v", period.State, period.CompletedAt)
	}
}

func weekly(states ...goals.State) goals.Goal {
	goal := goals.Goal{ID: "goal", Cadence: goals.Weekly, Measure: goals.Count, Target: 3, Repeating: true, AssigneeIDs: []string{"ben"}}
	day := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	for index, state := range states {
		period := goal.NewPeriod(fmt.Sprint("p", index), day.AddDate(0, 0, 7*index))
		period.State = state
		goal.Periods = append(goal.Periods, period)
	}
	return goal
}

func TestStreak(t *testing.T) {
	const completed, missed, paused, active = goals.Completed, goals.Missed, goals.Paused, goals.Active
	tests := []struct {
		name          string
		states        []goals.State
		current, best int
	}{
		{"none", nil, 0, 0},
		{"open period does not break it", []goals.State{completed, completed, active}, 2, 2},
		{"grace and current periods are pending", []goals.State{completed, completed, active, active}, 2, 2},
		{"a miss resets it", []goals.State{completed, completed, completed, missed, completed}, 1, 3},
		{"a pause is skipped", []goals.State{completed, completed, paused, paused, completed}, 3, 3},
		{"ends on a miss", []goals.State{completed, missed}, 0, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if current, best := weekly(test.states...).Streak(); current != test.current || best != test.best {
				t.Fatalf("got %d best %d", current, best)
			}
		})
	}
}

func TestAdvance(t *testing.T) {
	location := london(t)
	next := 0
	newID := func() string { next++; return fmt.Sprint("new", next) }
	states := func(goal goals.Goal) string {
		result := []string{}
		for _, period := range goal.Periods {
			result = append(result, period.Start[5:]+" "+string(period.State))
		}
		return strings.Join(result, ", ")
	}
	paused := weekly(goals.Paused)
	paused.Paused = true
	single := weekly(goals.Active)
	single.Repeating = false
	archived := weekly(goals.Active)
	archived.Archived = true
	tests := []struct {
		name    string
		goal    goals.Goal
		at      time.Time
		want    string
		changed int
	}{
		{"same week", weekly(goals.Active), time.Date(2026, 10, 11, 23, 0, 0, 0, location), "10-05 active", 0},
		{"grace period", weekly(goals.Active), time.Date(2026, 10, 12, 0, 0, 0, 0, location), "10-05 active, 10-12 active", 1},
		{"grace period over", weekly(goals.Active), time.Date(2026, 10, 14, 0, 0, 0, 0, location), "10-05 missed, 10-12 active", 2},
		{"weeks offline", weekly(goals.Completed), time.Date(2026, 11, 2, 12, 0, 0, 0, location), "10-05 completed, 10-12 missed, 10-19 missed, 10-26 active, 11-02 active", 4},
		{"paused", paused, time.Date(2026, 10, 20, 0, 0, 0, 0, location), "10-05 paused, 10-12 paused, 10-19 paused", 2},
		{"one-off", single, time.Date(2026, 10, 20, 0, 0, 0, 0, location), "10-05 missed", 1},
		{"archived", archived, time.Date(2026, 10, 20, 0, 0, 0, 0, location), "10-05 active", 0},
		{"starts later", weekly(goals.Active), time.Date(2026, 9, 20, 0, 0, 0, 0, location), "10-05 active", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := states(test.goal)
			advanced, changed := test.goal.Advance(test.at, location, newID)
			if states(advanced) != test.want || len(changed) != test.changed {
				t.Fatalf("got %s, %d changed", states(advanced), len(changed))
			}
			if states(test.goal) != before {
				t.Fatal("changed the original goal")
			}
			if _, again := advanced.Advance(test.at, location, newID); len(again) != 0 {
				t.Fatalf("second run changed %v", again)
			}
		})
	}
}

func TestPace(t *testing.T) {
	location := time.UTC
	goal := goals.Goal{Measure: goals.Count, Cadence: goals.Annual, Target: 12}
	year := goals.Period{Start: "2027-01-01", End: "2028-01-01", Target: 12, State: goals.Active}
	july := time.Date(2027, 7, 2, 12, 0, 0, 0, location)
	with := func(progress float64) goals.Period { period := year; period.Progress = progress; return period }
	weight := goals.Goal{Measure: goals.Value}
	weightYear := goals.Period{Start: "2027-01-01", End: "2028-01-01", StartValue: 80, Target: 70, Progress: 72}
	week := goals.Period{Start: "2026-12-21", End: "2026-12-28", Target: 3, Progress: 2}
	tests := []struct {
		name     string
		goal     goals.Goal
		period   goals.Period
		at       time.Time
		status   goals.PaceStatus
		delta    float64
		daysLeft int
	}{
		{"ahead", goal, with(8), july, goals.PaceAhead, 2, 183},
		{"behind", goal, with(4), july, goals.PaceBehind, -2, 183},
		{"on track", goal, with(6), july, goals.PaceOnTrack, 0, 183},
		{"complete", goal, with(12), july, goals.PaceComplete, 0, 183},
		{"counts down", weight, weightYear, july, goals.PaceAhead, 3, 183},
		{"last day of a small goal", goal, week, time.Date(2026, 12, 27, 18, 0, 0, 0, location), goals.PaceOnTrack, 2 - 3*6.75/7, 1},
		{"not started", goal, with(0), time.Date(2026, 12, 21, 0, 0, 0, 0, location), goals.PaceOnTrack, 0, 376},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pace := test.goal.PaceAt(test.period, test.at, location)
			if pace.Status != test.status || math.Abs(pace.Delta-test.delta) > 1e-9 || pace.DaysLeft != test.daysLeft {
				t.Fatalf("got %+v", pace)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	valid := goals.Goal{Title: " Run ", Cadence: goals.Weekly, Measure: goals.Count, Target: 3, Unit: " runs ", AssigneeIDs: []string{"ben", "ben"}}
	goal, err := valid.Normalize()
	if err != nil || goal.Title != "Run" || goal.Unit != "runs" || len(goal.AssigneeIDs) != 1 {
		t.Fatalf("got %+v %v", goal, err)
	}
	tests := map[string]func(*goals.Goal){
		"blank title":       func(goal *goals.Goal) { goal.Title = " " },
		"long title":        func(goal *goals.Goal) { goal.Title = strings.Repeat("a", 121) },
		"unknown period":    func(goal *goals.Goal) { goal.Cadence = "daily" },
		"unknown measure":   func(goal *goals.Goal) { goal.Measure = "vibes" },
		"nobody":            func(goal *goals.Goal) { goal.AssigneeIDs = []string{""} },
		"zero target":       func(goal *goals.Goal) { goal.Target = 0 },
		"not a number":      func(goal *goals.Goal) { goal.Target = math.NaN() },
		"infinite":          func(goal *goals.Goal) { goal.Target = math.Inf(1) },
		"no milestones":     func(goal *goals.Goal) { goal.Measure = goals.Milestones },
		"unnamed milestone": func(goal *goals.Goal) { goal.Measure, goal.Milestones = goals.Milestones, []goals.Milestone{{}} },
		"value repeats":     func(goal *goals.Goal) { goal.Measure, goal.Repeating = goals.Value, true },
		"value unchanged":   func(goal *goals.Goal) { goal.Measure, goal.StartValue = goals.Value, 3 },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			goal := valid
			change(&goal)
			if _, err := goal.Normalize(); !errors.Is(err, goals.ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestPreferences(t *testing.T) {
	if err := goals.DefaultPreferences().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, preferences := range []goals.Preferences{{CheckInWeekday: 0, CheckInTime: "18:00"}, {CheckInWeekday: 8, CheckInTime: "18:00"}, {CheckInWeekday: 1, CheckInTime: "6pm"}, {CheckInWeekday: 1, CheckInTime: "8:00"}} {
		if err := preferences.Validate(); !errors.Is(err, goals.ErrInvalid) {
			t.Errorf("%+v: %v", preferences, err)
		}
	}
}
