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
func (g Goal) Normalize() (Goal, error) {
	g.Title = strings.TrimSpace(g.Title)
	g.Notes = strings.TrimSpace(g.Notes)
	g.Unit = strings.TrimSpace(g.Unit)
	switch {
	case g.Title == "" || len([]rune(g.Title)) > 120:
		return g, invalid("title must be 1 to 120 characters")
	case len([]rune(g.Notes)) > 1000:
		return g, invalid("notes must be 1000 characters or fewer")
	case len([]rune(g.Unit)) > 20:
		return g, invalid("unit must be 20 characters or fewer")
	case g.Cadence != Weekly && g.Cadence != Monthly && g.Cadence != Annual:
		return g, invalid("period must be weekly, monthly or annual")
	case g.Flower != "" && !slices.Contains(Flowers, g.Flower):
		return g, invalid("flower must be daisy, tulip, sunflower, bluebell or lupin")
	}

	assignees := make([]string, 0, len(g.AssigneeIDs))
	for _, id := range g.AssigneeIDs {
		if id != "" && !slices.Contains(assignees, id) {
			assignees = append(assignees, id)
		}
	}
	if len(assignees) == 0 {
		return g, invalid("assign at least one person")
	}
	g.AssigneeIDs = assignees

	if g.Measure != Milestones {
		g.Milestones = nil
	}
	if g.Measure != Value {
		g.StartValue = 0
	}
	return g.normalizeMeasure()
}

func (g Goal) normalizeMeasure() (Goal, error) {
	switch g.Measure {
	case Count:
		if !validAmount(g.Target) || g.Target <= 0 {
			return g, invalid("target must be greater than zero")
		}
	case Done:
		g.Target, g.Unit = 1, ""
	case Milestones:
		if len(g.Milestones) == 0 || len(g.Milestones) > maximumMilestones {
			return g, invalid("add between 1 and 50 milestones")
		}
		milestones, err := normalizeMilestones(g.Milestones)
		if err != nil {
			return g, err
		}
		g.Milestones = milestones
		g.Target, g.Unit = float64(len(milestones)), ""
	case Value:
		if g.Repeating {
			return g, invalid("goals that reach a value cannot repeat")
		}
		if !validAmount(g.Target) || !validAmount(g.StartValue) || g.Target == g.StartValue {
			return g, invalid("target and starting value must be different numbers")
		}
	default:
		return g, invalid("measure must be count, done, milestones or value")
	}
	return g, nil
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

func (g Goal) AssignedTo(userID string) bool {
	return slices.Contains(g.AssigneeIDs, userID)
}

// NewEntry checks a progress entry against the goal and one of its periods.
func (g Goal) NewEntry(period Period, entry Entry, now time.Time, location *time.Location) (Entry, error) {
	if !g.AssignedTo(entry.UserID) {
		return Entry{}, ErrNotAssignee
	}
	if g.Archived || period.State == Paused || !period.Open(now, location) {
		return Entry{}, ErrClosed
	}
	if entry.ID == "" || len(entry.ID) > 64 {
		return Entry{}, invalid("progress needs an identifier")
	}
	entry.PeriodID = period.ID
	entry.CreatedAt = now
	if g.Measure != Milestones {
		entry.MilestoneID = ""
	}
	return g.checkAmount(period, entry)
}

func (g Goal) checkAmount(period Period, entry Entry) (Entry, error) {
	switch g.Measure {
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
		if !slices.ContainsFunc(g.Milestones, func(item Milestone) bool { return item.ID == entry.MilestoneID }) {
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
func (g Goal) Status(now time.Time, location *time.Location) Status {
	if len(g.Periods) == 0 {
		return StatusUpcoming
	}
	latest := g.Periods[len(g.Periods)-1]
	switch {
	case g.Paused:
		return StatusPaused
	case now.Before(latest.StartsAt(location)):
		return StatusUpcoming
	case g.Repeating:
		return StatusActive
	case latest.State == Completed:
		return StatusCompleted
	case latest.State == Missed:
		return StatusMissed
	default:
		return StatusActive
	}
}
