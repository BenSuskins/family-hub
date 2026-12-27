package chores

import (
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

type AssignmentStatus string

const (
	AssignmentStatusAssigned   AssignmentStatus = "assigned"
	AssignmentStatusCompleted  AssignmentStatus = "completed"
	AssignmentStatusReassigned AssignmentStatus = "reassigned"
)

type Chore struct {
	IsForecast      bool
	ID              string
	Name            string
	Description     string
	CreatedByUserID string
	CategoryID      *string

	AssignedToUserID  *string
	LastAssignedIndex int
	EligibleAssignees []string

	DueDate *time.Time
	DueTime *string

	RecurrenceType  choredomain.RecurrenceType
	RecurrenceValue string
	RecurOnComplete bool
	SeriesID        *string

	// RecurrenceUntil is the latest due date, and RecurrenceCount the most
	// completed or skipped tasks. Nil means no limit.
	RecurrenceUntil *time.Time
	RecurrenceCount *int

	Status            choredomain.Status
	ResolvedAt        *time.Time
	ResolvedByUserID  *string
	CompletedAt       *time.Time
	CompletedByUserID *string

	CreatedAt time.Time
	UpdatedAt time.Time
}

// ChoreSeries is what the occurrences of a recurring chore share, including who
// can be assigned and who was assigned last.
type ChoreSeries struct {
	ID              string
	Name            string
	Description     string
	CreatedByUserID string
	CategoryID      *string

	DueTime *string

	RecurrenceType  choredomain.RecurrenceType
	RecurrenceValue string
	RecurOnComplete bool
	RecurrenceUntil *time.Time
	RecurrenceCount *int

	RotationCursorUserID *string
	DeletedAt            *time.Time

	EligibleAssignees []string

	CreatedAt time.Time
	UpdatedAt time.Time
}

type ChoreAssignment struct {
	ID          string
	ChoreID     string
	UserID      string
	AssignedAt  time.Time
	CompletedAt *time.Time
	Status      AssignmentStatus
}
