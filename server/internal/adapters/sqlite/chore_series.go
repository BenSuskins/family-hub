package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

const choreSeriesColumns = `id, name, description, created_by_user_id, category_id,
		due_time,
		recurrence_type, recurrence_value, recur_on_complete, recurrence_until, recurrence_count,
		rotation_cursor_user_id, deleted_at,
		created_at, updated_at`

type ChoreSeriesRepository struct {
	database queryConnection
}

func NewChoreSeriesRepository(database *sql.DB) *ChoreSeriesRepository {
	return &ChoreSeriesRepository{database: database}
}

func (c *ChoreSeriesRepository) FindByID(ctx context.Context, id string) (*choreapp.Series, error) {
	var series choreapp.Series
	err := sqlscan.Get(ctx, c.database, &series,
		fmt.Sprintf("SELECT %s FROM chore_series WHERE id = ?", choreSeriesColumns), id,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding chore series by id: %w", err)
	}

	assignees, err := c.EligibleAssignees(ctx, series.ID)
	if err != nil {
		return nil, err
	}
	series.EligibleAssignees = assignees
	return &series, nil
}

func (c *ChoreSeriesRepository) Create(ctx context.Context, series choreapp.Series) (choreapp.Series, error) {
	if series.ID == "" {
		series.ID = uuid.New().String()
	}
	now := time.Now()
	series.CreatedAt = now
	series.UpdatedAt = now
	if series.RecurrenceType == "" {
		series.RecurrenceType = choredomain.RecurrenceNone
	}

	_, err := c.database.ExecContext(
		ctx,
		`INSERT INTO chore_series (id, name, description, created_by_user_id, category_id,
			due_time,
			recurrence_type, recurrence_value, recur_on_complete, recurrence_until, recurrence_count,
			rotation_cursor_user_id, deleted_at,
			created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		series.ID,
		series.Name,
		series.Description,
		series.CreatedByUserID,
		series.CategoryID,
		series.DueTime,
		series.RecurrenceType,
		series.RecurrenceValue,
		series.RecurOnComplete,
		series.RecurrenceUntil,
		series.RecurrenceCount,
		series.RotationCursorUserID,
		series.DeletedAt,
		series.CreatedAt,
		series.UpdatedAt,
	)
	if err != nil {
		return choreapp.Series{}, fmt.Errorf("creating chore series: %w", err)
	}
	return series, nil
}

func (c *ChoreSeriesRepository) Update(ctx context.Context, series choreapp.Series) error {
	series.UpdatedAt = time.Now()
	_, err := c.database.ExecContext(
		ctx,
		`UPDATE chore_series SET name = ?, description = ?, category_id = ?,
			due_time = ?,
			recurrence_type = ?, recurrence_value = ?, recur_on_complete = ?, recurrence_until = ?, recurrence_count = ?,
			rotation_cursor_user_id = ?, deleted_at = ?,
			updated_at = ?
		WHERE id = ?`,
		series.Name,
		series.Description,
		series.CategoryID,
		series.DueTime,
		series.RecurrenceType,
		series.RecurrenceValue,
		series.RecurOnComplete,
		series.RecurrenceUntil,
		series.RecurrenceCount,
		series.RotationCursorUserID,
		series.DeletedAt,
		series.UpdatedAt,
		series.ID,
	)
	if err != nil {
		return fmt.Errorf("updating chore series: %w", err)
	}
	return nil
}

func (c *ChoreSeriesRepository) SetRotationCursor(ctx context.Context, seriesID string, userID string) error {
	_, err := c.database.ExecContext(ctx,
		"UPDATE chore_series SET rotation_cursor_user_id = ?, updated_at = ? WHERE id = ?",
		userID, time.Now(), seriesID,
	)
	if err != nil {
		return fmt.Errorf("setting rotation cursor: %w", err)
	}
	return nil
}

func (c *ChoreSeriesRepository) MarkDeleted(ctx context.Context, seriesID string) error {
	_, err := c.database.ExecContext(ctx,
		"UPDATE chore_series SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		time.Now(), time.Now(), seriesID,
	)
	if err != nil {
		return fmt.Errorf("marking series deleted: %w", err)
	}
	return nil
}

func (c *ChoreSeriesRepository) SetEligibleAssignees(ctx context.Context, seriesID string, userIDs []string) error {
	return withTransaction(ctx, c.database, func(connection queryConnection) error {
		if _, err := connection.ExecContext(
			ctx,
			"DELETE FROM chore_series_eligible_assignees WHERE series_id = ?",
			seriesID,
		); err != nil {
			return err
		}
		for _, userID := range userIDs {
			if _, err := connection.ExecContext(
				ctx,
				"INSERT INTO chore_series_eligible_assignees (series_id,user_id) VALUES (?,?)",
				seriesID,
				userID,
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *ChoreSeriesRepository) EligibleAssignees(ctx context.Context, seriesID string) ([]string, error) {
	var userIDs []string
	err := sqlscan.Select(ctx, c.database, &userIDs,
		"SELECT user_id FROM chore_series_eligible_assignees WHERE series_id = ? ORDER BY user_id",
		seriesID,
	)
	if err != nil {
		return nil, fmt.Errorf("finding series eligible assignees: %w", err)
	}
	return userIDs, nil
}

func (c *ChoreSeriesRepository) FindAll(ctx context.Context) ([]choreapp.Series, error) {
	var identifiers []string
	if err := sqlscan.Select(
		ctx,
		c.database,
		&identifiers,
		"SELECT id FROM chore_series ORDER BY name COLLATE NOCASE,id",
	); err != nil {
		return nil, err
	}
	result := []choreapp.Series{}
	for _, identifier := range identifiers {
		definition, err := c.FindByID(ctx, identifier)
		if err != nil {
			return nil, err
		}
		if definition != nil {
			result = append(result, *definition)
		}
	}
	return result, nil
}
