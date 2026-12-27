package chores

import (
	"context"
	"errors"
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

var ErrChoreNotFound = errors.New("chore not found")

type Order string

const (
	OrderDueDate   Order = "due_date"
	OrderCompleted Order = "completed"
	OrderHistory   Order = "history"
)

type Filter struct {
	Status            *choredomain.Status
	Statuses          []choredomain.Status
	RecurrenceTypes   []choredomain.RecurrenceType
	AssignedToUser    *string
	CategoryID        *string
	DueBefore         *time.Time
	DueAfter          *time.Time
	OrderBy           Order
	Limit             int
	OnlyNextPerSeries bool
	IncludeHistory    bool
	HistoryOnly       bool
	SeriesID          *string
	AfterID           string
}

type Repository interface {
	Transact(context.Context, func(Repository, AssignmentRepository, UserRepository, SeriesRepository) error) error

	FindByID(ctx context.Context, id string) (Chore, error)
	FindAll(ctx context.Context, filter Filter) ([]Chore, error)
	Create(ctx context.Context, chore Chore) (Chore, error)
	Update(ctx context.Context, chore Chore) error
	FindOverdue(ctx context.Context, now time.Time) ([]Chore, error)
	MarkOverdue(ctx context.Context, choreID string) error
	SetEligibleAssignees(ctx context.Context, choreID string, userIDs []string) error
	EligibleAssignees(ctx context.Context, choreID string) ([]string, error)
	CountBySeries(ctx context.Context, seriesID string) (int, error)
}

type AssignmentRepository interface {
	Create(context.Context, Assignment) (Assignment, error)
	MarkReassigned(context.Context, string) error
}

type UserRepository interface {
	FindCandidateIDs(context.Context) ([]string, error)
}

type SeriesRepository interface {
	FindAll(context.Context) ([]Series, error)
	// FindByID returns nil without an error when the series does not exist.
	FindByID(ctx context.Context, id string) (*Series, error)
	Create(ctx context.Context, series Series) (Series, error)
	Update(ctx context.Context, series Series) error
	SetRotationCursor(ctx context.Context, seriesID string, userID string) error
	MarkDeleted(ctx context.Context, seriesID string) error
	SetEligibleAssignees(ctx context.Context, seriesID string, userIDs []string) error
}
