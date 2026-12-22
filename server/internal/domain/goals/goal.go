package goals

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

type Cadence string

const (
	Weekly  Cadence = "weekly"
	Monthly Cadence = "monthly"
	Annual  Cadence = "annual"
)

type Measure string

const (
	Count      Measure = "count"
	Done       Measure = "done"
	Milestones Measure = "milestones"
	Value      Measure = "value"
)

var (
	ErrInvalid     = errors.New("invalid goal")
	ErrNotFound    = errors.New("goal not found")
	ErrNotAssignee = errors.New("only people assigned to this goal can log progress")
	ErrClosed      = errors.New("this goal period is not open for progress")
	ErrConflict    = errors.New("progress was already logged")

	ErrUnknownPerson = fmt.Errorf("%w: assigned person not found", ErrInvalid)
)

const (
	maximumAmount     = 1e9
	maximumMilestones = 50
)

// Flowers are the plants the app can draw.
var Flowers = []string{"daisy", "tulip", "sunflower", "bluebell", "lupin"}

type Milestone struct{ ID, Title string }

type Goal struct {
	ID, Title, Notes   string
	Cadence            Cadence
	Measure            Measure
	Repeating          bool
	Target, StartValue float64
	Unit               string
	// Flower is the plant people chose, or empty to let the app pick one.
	Flower           string
	Paused, Archived bool
	CreatedByUserID  string
	CreatedAt        time.Time
	AssigneeIDs      []string
	Milestones       []Milestone
	// Periods are ordered from oldest to newest.
	Periods []Period
}

func invalid(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }

// Normalize trims text and applies the rules shared by new and edited goals.
func (goal Goal) Normalize() (Goal, error) {
	goal.Title = strings.TrimSpace(goal.Title)
	goal.Notes = strings.TrimSpace(goal.Notes)
	goal.Unit = strings.TrimSpace(goal.Unit)
	switch {
	case goal.Title == "" || len([]rune(goal.Title)) > 120:
		return goal, invalid("title must be 1 to 120 characters")
	case len([]rune(goal.Notes)) > 1000:
		return goal, invalid("notes must be 1000 characters or fewer")
	case len([]rune(goal.Unit)) > 20:
		return goal, invalid("unit must be 20 characters or fewer")
	case goal.Cadence != Weekly && goal.Cadence != Monthly && goal.Cadence != Annual:
		return goal, invalid("period must be weekly, monthly or annual")
	case goal.Flower != "" && !slices.Contains(Flowers, goal.Flower):
		return goal, invalid("flower must be daisy, tulip, sunflower, bluebell or lupin")
	}

	assignees := make([]string, 0, len(goal.AssigneeIDs))
	for _, id := range goal.AssigneeIDs {
		if id != "" && !slices.Contains(assignees, id) {
			assignees = append(assignees, id)
		}
	}
	if len(assignees) == 0 {
		return goal, invalid("assign at least one person")
	}
	goal.AssigneeIDs = assignees

	if goal.Measure != Milestones {
		goal.Milestones = nil
	}
	if goal.Measure != Value {
		goal.StartValue = 0
	}
	return goal.normalizeMeasure()
}

func (goal Goal) normalizeMeasure() (Goal, error) {
	switch goal.Measure {
	case Count:
		if !validAmount(goal.Target) || goal.Target <= 0 {
			return goal, invalid("target must be greater than zero")
		}
	case Done:
		goal.Target, goal.Unit = 1, ""
	case Milestones:
		if len(goal.Milestones) == 0 || len(goal.Milestones) > maximumMilestones {
			return goal, invalid("add between 1 and 50 milestones")
		}
		milestones, err := normalizeMilestones(goal.Milestones)
		if err != nil {
			return goal, err
		}
		goal.Milestones = milestones
		goal.Target, goal.Unit = float64(len(milestones)), ""
	case Value:
		if goal.Repeating {
			return goal, invalid("goals that reach a value cannot repeat")
		}
		if !validAmount(goal.Target) || !validAmount(goal.StartValue) || goal.Target == goal.StartValue {
			return goal, invalid("target and starting value must be different numbers")
		}
	default:
		return goal, invalid("measure must be count, done, milestones or value")
	}
	return goal, nil
}

func normalizeMilestones(milestones []Milestone) ([]Milestone, error) {
	normalized := make([]Milestone, len(milestones))
	for index, milestone := range milestones {
		milestone.Title = strings.TrimSpace(milestone.Title)
		if milestone.Title == "" || len([]rune(milestone.Title)) > 120 {
			return nil, invalid("milestone titles must be 1 to 120 characters")
		}
		normalized[index] = milestone
	}
	return normalized, nil
}

func validAmount(value float64) bool {
	return !math.IsNaN(value) && math.Abs(value) <= maximumAmount
}

func (goal Goal) AssignedTo(userID string) bool {
	return slices.Contains(goal.AssigneeIDs, userID)
}

// NewEntry checks a progress entry against the goal and one of its periods.
func (goal Goal) NewEntry(period Period, entry Entry, now time.Time, location *time.Location) (Entry, error) {
	if !goal.AssignedTo(entry.UserID) {
		return Entry{}, ErrNotAssignee
	}
	if goal.Archived || period.State == Paused || !period.Open(now, location) {
		return Entry{}, ErrClosed
	}
	if entry.ID == "" || len(entry.ID) > 64 {
		return Entry{}, invalid("progress needs an identifier")
	}
	entry.PeriodID = period.ID
	entry.CreatedAt = now
	if goal.Measure != Milestones {
		entry.MilestoneID = ""
	}
	return goal.checkAmount(period, entry)
}

func (goal Goal) checkAmount(period Period, entry Entry) (Entry, error) {
	switch goal.Measure {
	case Count:
		if !validAmount(entry.Amount) || entry.Amount <= 0 {
			return Entry{}, invalid("progress must be greater than zero")
		}
	case Value:
		if !validAmount(entry.Amount) {
			return Entry{}, invalid("value must be a number")
		}
	case Done:
		if len(period.Entries) > 0 {
			return Entry{}, ErrConflict
		}
		entry.Amount = 1
	case Milestones:
		if !slices.ContainsFunc(goal.Milestones, func(item Milestone) bool { return item.ID == entry.MilestoneID }) {
			return Entry{}, invalid("milestone not found")
		}
		if slices.ContainsFunc(period.Entries, func(item Entry) bool { return item.MilestoneID == entry.MilestoneID }) {
			return Entry{}, ErrConflict
		}
		entry.Amount = 1
	}
	return entry, nil
}

type Status string

const (
	StatusUpcoming  Status = "upcoming"
	StatusActive    Status = "active"
	StatusPaused    Status = "paused"
	StatusCompleted Status = "completed"
	StatusMissed    Status = "missed"
)

// Status describes the goal as a whole. A repeating goal stays active after a
// completed period because another one follows.
func (goal Goal) Status(now time.Time, location *time.Location) Status {
	if len(goal.Periods) == 0 {
		return StatusUpcoming
	}
	latest := goal.Periods[len(goal.Periods)-1]
	switch {
	case goal.Paused:
		return StatusPaused
	case now.Before(latest.StartsAt(location)):
		return StatusUpcoming
	case goal.Repeating:
		return StatusActive
	case latest.State == Completed:
		return StatusCompleted
	case latest.State == Missed:
		return StatusMissed
	default:
		return StatusActive
	}
}
