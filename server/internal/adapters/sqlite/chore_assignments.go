package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

type ChoreAssignmentRepository struct {
	database queryConnection
}

func NewChoreAssignmentRepository(database *sql.DB) *ChoreAssignmentRepository {
	return &ChoreAssignmentRepository{database: database}
}

func (c *ChoreAssignmentRepository) Create(
	ctx context.Context,
	assignment choreapp.Assignment,
) (choreapp.Assignment, error) {
	if assignment.ID == "" {
		assignment.ID = uuid.New().String()
	}
	assignment.AssignedAt = time.Now()
	if assignment.Status == "" {
		assignment.Status = choreapp.AssignmentStatusAssigned
	}

	_, err := c.database.ExecContext(ctx,
		`INSERT INTO chore_assignments (id, chore_id, user_id, assigned_at, completed_at, status)
		VALUES (?, ?, ?, ?, ?, ?)`,
		assignment.ID, assignment.ChoreID, assignment.UserID,
		assignment.AssignedAt, assignment.CompletedAt, assignment.Status,
	)
	if err != nil {
		return choreapp.Assignment{}, fmt.Errorf("creating chore assignment: %w", err)
	}
	return assignment, nil
}

func (c *ChoreAssignmentRepository) FindByChoreID(ctx context.Context, choreID string) ([]choreapp.Assignment, error) {
	var assignments []choreapp.Assignment
	err := sqlscan.Select(ctx, c.database, &assignments,
		`SELECT id, chore_id, user_id, assigned_at, completed_at, status
		FROM chore_assignments WHERE chore_id = ? ORDER BY assigned_at DESC`, choreID,
	)
	if err != nil {
		return nil, fmt.Errorf("finding assignments by chore: %w", err)
	}
	return assignments, nil
}

func (c *ChoreAssignmentRepository) MarkReassigned(ctx context.Context, choreID string) error {
	_, err := c.database.ExecContext(ctx,
		`UPDATE chore_assignments SET status = ?
		WHERE chore_id = ? AND status = 'assigned'`,
		choreapp.AssignmentStatusReassigned, choreID,
	)
	if err != nil {
		return fmt.Errorf("marking assignment reassigned: %w", err)
	}
	return nil
}
