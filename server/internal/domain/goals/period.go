package goals

import (
	"math"
	"time"
)

const (
	dayLayout = "2006-01-02"
	// GraceDays keeps an ended period open so a forgotten entry can still count.
	GraceDays = 2
)

type State string

const (
	Active    State = "active"
	Completed State = "completed"
	Missed    State = "missed"
	Paused    State = "paused"
)

type Entry struct {
	ID, PeriodID, UserID string
	Amount               float64
	MilestoneID          string
	CreatedAt            time.Time
}

// Period is one week, month or year of a goal. Start and End are household
// calendar days, and End is the first day after the period.
type Period struct {
	ID, GoalID, Start, End       string
	Target, StartValue, Progress float64
	State                        State
	CompletedAt                  *time.Time
	Entries                      []Entry
}

// Bounds returns the period containing day. Weeks start on Monday.
func Bounds(cadence Cadence, day time.Time) (start, end time.Time) {
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	switch cadence {
	case Weekly:
		start = day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		return start, start.AddDate(0, 0, 7)
	case Monthly:
		start = time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(0, 1, 0)
	case Annual:
		fallthrough
	default:
		start = time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(1, 0, 0)
	}
}

func FormatDay(day time.Time) string { return day.Format(dayLayout) }

// parseDay reads a day written by FormatDay. An unreadable day becomes the zero time.
func parseDay(day string) time.Time {
	parsed, err := time.Parse(dayLayout, day)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func startOfDay(day string, offset int, location *time.Location) time.Time {
	parsed := parseDay(day)
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day()+offset, 0, 0, 0, 0, location)
}

// LastDay is the final calendar day of the period.
func (period Period) LastDay() string {
	return FormatDay(startOfDay(period.End, -1, time.UTC))
}

func (period Period) StartsAt(location *time.Location) time.Time {
	return startOfDay(period.Start, 0, location)
}

func (period Period) EndsAt(location *time.Location) time.Time {
	return startOfDay(period.End, 0, location)
}

// ClosesAt is the end of the grace period, when the result becomes final.
func (period Period) ClosesAt(location *time.Location) time.Time {
	return startOfDay(period.End, GraceDays, location)
}

func (period Period) Open(now time.Time, location *time.Location) bool {
	return !now.Before(period.StartsAt(location)) && now.Before(period.ClosesAt(location))
}

func (period Period) Current(now time.Time, location *time.Location) bool {
	return !now.Before(period.StartsAt(location)) && now.Before(period.EndsAt(location))
}

// NewPeriod opens the period containing day.
func (goal Goal) NewPeriod(identifier string, day time.Time) Period {
	start, end := Bounds(goal.Cadence, day)
	state := Active
	if goal.Paused {
		state = Paused
	}
	return Period{ID: identifier, GoalID: goal.ID, Start: FormatDay(start), End: FormatDay(end), Target: goal.Target, StartValue: goal.StartValue, Progress: goal.StartValue, State: state}
}

// Recalculate derives progress and completion from the period's entries.
func (period Period) Recalculate(measure Measure, now time.Time) Period {
	progress := period.StartValue
	switch measure {
	case Value:
		if count := len(period.Entries); count > 0 {
			progress = period.Entries[count-1].Amount
		}
	case Count, Milestones, Done:
		fallthrough
	default:
		progress = 0
		for _, entry := range period.Entries {
			progress += entry.Amount
		}
	}
	// Remove noise from adding decimals, such as 0.1 + 0.2.
	period.Progress = math.Round(progress*1e6) / 1e6
	if period.reached() {
		if period.State != Completed {
			period.State = Completed
			completed := now
			period.CompletedAt = &completed
		}
		return period
	}
	if period.State == Completed {
		period.State = Active
	}
	period.CompletedAt = nil
	return period
}

func (period Period) reached() bool {
	if period.Target < period.StartValue {
		return period.Progress <= period.Target
	}
	return period.Progress >= period.Target
}

// Fraction is progress between 0 and 1, including for goals that count down.
func (period Period) Fraction() float64 {
	span := period.Target - period.StartValue
	if span == 0 {
		return 0
	}
	return math.Max(0, math.Min(1, (period.Progress-period.StartValue)/span))
}

// Advance closes periods whose grace period has passed and opens the ones that
// have started since. It returns the goal and the periods that changed.
func (goal Goal) Advance(now time.Time, location *time.Location, newID func() string) (Goal, []Period) {
	if len(goal.Periods) == 0 || goal.Archived {
		return goal, nil
	}
	periods := append([]Period(nil), goal.Periods...)
	changed := map[int]bool{}
	if goal.Repeating {
		for !now.Before(periods[len(periods)-1].EndsAt(location)) {
			next := parseDay(periods[len(periods)-1].End)
			periods = append(periods, goal.NewPeriod(newID(), next))
			changed[len(periods)-1] = true
		}
	}
	for index, period := range periods {
		if period.State == Active && !now.Before(period.ClosesAt(location)) {
			periods[index].State = Missed
			changed[index] = true
		}
	}
	goal.Periods = periods
	result := make([]Period, 0, len(changed))
	for index, period := range periods {
		if changed[index] {
			result = append(result, period)
		}
	}
	return goal, result
}

// Streak counts completed periods in a row. Paused periods and periods that are
// still open do not break it.
func (goal Goal) Streak() (current, best int) {
	run := 0
	for _, period := range goal.Periods {
		switch period.State {
		case Completed:
			run++
			best = max(best, run)
		case Missed:
			run = 0
		case Active, Paused:
		}
	}
	return run, best
}

type PaceStatus string

const (
	PaceComplete PaceStatus = "complete"
	PaceAhead    PaceStatus = "ahead"
	PaceOnTrack  PaceStatus = "on_track"
	PaceBehind   PaceStatus = "behind"
)

type Pace struct {
	Status PaceStatus
	// Delta is how far progress is ahead of (or behind) an even pace.
	Delta     float64
	Remaining float64
	DaysLeft  int
}

// PaceAt compares progress with the time elapsed. Small differences count as on
// track, so a goal of three runs a week does not nag on Tuesday.
func (goal Goal) PaceAt(period Period, now time.Time, location *time.Location) Pace {
	starts, ends := period.StartsAt(location), period.EndsAt(location)
	pace := Pace{Status: PaceOnTrack, Remaining: math.Abs(period.Target - period.Progress)}
	if now.Before(ends) {
		pace.DaysLeft = int(math.Ceil(ends.Sub(now).Hours() / 24))
	}
	if period.reached() {
		return Pace{Status: PaceComplete, DaysLeft: pace.DaysLeft}
	}
	if goal.Measure != Count && goal.Measure != Value || now.Before(starts) {
		return pace
	}
	elapsed := math.Min(1, float64(now.Sub(starts))/float64(ends.Sub(starts)))
	span := math.Abs(period.Target - period.StartValue)
	achieved := period.Progress - period.StartValue
	if period.Target < period.StartValue {
		achieved = -achieved
	}
	pace.Delta = achieved - elapsed*span
	tolerance := span * 0.05
	if goal.Measure == Count {
		tolerance = math.Max(1, tolerance)
	}
	if pace.Delta >= tolerance {
		pace.Status = PaceAhead
	} else if pace.Delta <= -tolerance {
		pace.Status = PaceBehind
	}
	return pace
}

type Preferences struct {
	CheckInEnabled bool
	// CheckInWeekday uses Apple's numbering: 1 is Sunday.
	CheckInWeekday int
	CheckInTime    string
	// NotifyWhenAssigned covers goals given by someone else.
	NotifyWhenAssigned bool
}

func DefaultPreferences() Preferences {
	return Preferences{CheckInEnabled: true, CheckInWeekday: 1, CheckInTime: "18:00", NotifyWhenAssigned: true}
}

func (preferences Preferences) Validate() error {
	parsed, err := time.Parse("15:04", preferences.CheckInTime)
	if err != nil || parsed.Format("15:04") != preferences.CheckInTime {
		return invalid("check-in time must use HH:mm")
	}
	if preferences.CheckInWeekday < 1 || preferences.CheckInWeekday > 7 {
		return invalid("check-in weekday must be 1 to 7")
	}
	return nil
}
