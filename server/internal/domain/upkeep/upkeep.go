// Package upkeep holds the rules for services, checks and renewals around the home.
package upkeep

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	dateLayout     = "2006-01-02"
	maximumText    = 100
	maximumPence   = 100_000_000
	maximumRepeat  = 120
	maximumEntryID = 64
)

var (
	ErrNotFound = errors.New("upkeep item not found")
	ErrInvalid  = errors.New("invalid upkeep item")
	ErrConflict = errors.New("upkeep entry ID is already used")
)

// Job is something that needs doing by a date, once or every few months.
type Job struct {
	ID, Name string
	// Due is a household date, YYYY-MM-DD.
	Due string
	// RepeatMonths is 0 for something that happens once.
	RepeatMonths, CostPence int
	Contact                 string
}

// Entry records that a job was done. JobID is empty once the job is deleted.
type Entry struct {
	ID, JobID, Name, DoneOn string
	CostPence               int
}

// Reminders is the family's choice of when upkeep appears on Home and in a notification.
type Reminders struct {
	Enabled  bool
	LeadDays int
}

// LeadChoices are the numbers of days that a reminder can come before the due date.
var LeadChoices = []int{7, 14, 30}

// DefaultReminders applies until someone changes the setting.
var DefaultReminders = Reminders{Enabled: true, LeadDays: 14}

// Book is everything that the upkeep screens show.
type Book struct {
	Jobs      []Job
	History   []Entry
	Reminders Reminders
}

// Normalize trims and checks a job.
func (job Job) Normalize() (Job, error) {
	job.Name, job.Contact = strings.TrimSpace(job.Name), strings.TrimSpace(job.Contact)
	if job.Name == "" || utf8.RuneCountInString(job.Name) > maximumText {
		return Job{}, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, maximumText)
	}
	if utf8.RuneCountInString(job.Contact) > maximumText {
		return Job{}, fmt.Errorf("%w: contact must have at most %d characters", ErrInvalid, maximumText)
	}
	if _, err := parseDate(job.Due); err != nil {
		return Job{}, err
	}
	if job.RepeatMonths < 0 || job.RepeatMonths > maximumRepeat {
		return Job{}, fmt.Errorf("%w: repeatMonths must be between 0 and %d", ErrInvalid, maximumRepeat)
	}
	return job, checkCost(job.CostPence)
}

// Validate checks an entry against today's household date.
func (entry Entry) Validate(today string) error {
	if entry.ID == "" || len(entry.ID) > maximumEntryID {
		return fmt.Errorf("%w: id must have 1 to %d characters", ErrInvalid, maximumEntryID)
	}
	if _, err := parseDate(entry.DoneOn); err != nil {
		return err
	}
	if entry.DoneOn > today {
		return fmt.Errorf("%w: doneOn cannot be in the future", ErrInvalid)
	}
	return checkCost(entry.CostPence)
}

// Validate checks that the lead time is one of the choices.
func (reminders Reminders) Validate() error {
	if !slices.Contains(LeadChoices, reminders.LeadDays) {
		return fmt.Errorf("%w: leadDays must be 7, 14 or 30", ErrInvalid)
	}
	return nil
}

// NextDue counts a job's repeat from the day it was done. A short month ends early,
// so a month after 31 January is the last day of February. A job that does not
// repeat has no next date.
func (job Job) NextDue(doneOn string) (string, error) {
	if job.RepeatMonths == 0 {
		return "", nil
	}
	done, err := parseDate(doneOn)
	if err != nil {
		return "", err
	}
	month := time.Date(done.Year(), done.Month()+time.Month(job.RepeatMonths), 1, 0, 0, 0, 0, time.UTC)
	lastDay := month.AddDate(0, 1, -1).Day()
	return month.AddDate(0, 0, min(done.Day(), lastDay)-1).Format(dateLayout), nil
}

func parseDate(value string) (time.Time, error) {
	date, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: dates must be YYYY-MM-DD", ErrInvalid)
	}
	return date, nil
}

func checkCost(pence int) error {
	if pence < 0 || pence > maximumPence {
		return fmt.Errorf("%w: cost must be between 0 and %d pence", ErrInvalid, maximumPence)
	}
	return nil
}
