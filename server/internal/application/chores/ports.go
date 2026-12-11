package chores

import (
	"context"
	"errors"
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

var ErrChoreNotFound = errors.New("chore not found")

type ChoreOrder string

const (
	OrderDueDate   ChoreOrder = "due_date"
	OrderCompleted ChoreOrder = "completed"
	OrderHistory   ChoreOrder = "history"
)

type ChoreFilter struct {
	Status            *choredomain.Status
	Statuses          []choredomain.Status
	RecurrenceTypes   []choredomain.RecurrenceType
	AssignedToUser    *string
	CategoryID        *string
	DueBefore         *time.Time
	DueAfter          *time.Time
	OrderBy           ChoreOrder
	Limit             int
	OnlyNextPerSeries bool
	IncludeHistory    bool
	HistoryOnly       bool
	SeriesID          *string
	AfterID           string
}

type ChoreRepository interface {
	Transact(context.Context, func(ChoreRepository, ChoreAssignmentRepository, UserRepository, ChoreSeriesRepository) error) error

	FindByID(ctx context.Context, id string) (Chore, error)
	FindAll(ctx context.Context, filter ChoreFilter) ([]Chore, error)
	Create(ctx context.Context, chore Chore) (Chore, error)
	Update(ctx context.Context, chore Chore) error
	FindOverdueChores(ctx context.Context, now time.Time) ([]Chore, error)
	MarkOverdue(ctx context.Context, choreID string) error
	SetEligibleAssignees(ctx context.Context, choreID string, userIDs []string) error
	GetEligibleAssignees(ctx context.Context, choreID string) ([]string, error)
	CountBySeries(ctx context.Context, seriesID string) (int, error)
}

type ChoreAssignmentRepository interface {
	Create(context.Context, ChoreAssignment) (ChoreAssignment, error)
	MarkReassigned(context.Context, string) error
}

type UserRepository interface {
	FindCandidateIDs(context.Context) ([]string, error)
}

type ChoreSeriesRepository interface {
	FindAll(context.Context) ([]ChoreSeries, error)
	// FindByID returns the series, or (nil, nil) when no such series exists, so
	// callers can fall back to per-occurrence fields during the migration window.
	FindByID(ctx context.Context, id string) (*ChoreSeries, error)
	Create(ctx context.Context, series ChoreSeries) (ChoreSeries, error)
	Update(ctx context.Context, series ChoreSeries) error
	SetRotationCursor(ctx context.Context, seriesID string, userID string) error
	MarkDeleted(ctx context.Context, seriesID string) error
	SetEligibleAssignees(ctx context.Context, seriesID string, userIDs []string) error
}
