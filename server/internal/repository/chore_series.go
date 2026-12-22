package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/google/uuid"
)

const choreSeriesColumns = `id, name, description, created_by_user_id, category_id,
		due_time,
		recurrence_type, recurrence_value, recur_on_complete, recurrence_until, recurrence_count,
		rotation_cursor_user_id, deleted_at,
		created_at, updated_at`

type ChoreSeriesRepository interface {
	FindAll(context.Context) ([]choreapp.ChoreSeries, error)
	// FindByID returns the series, or (nil, nil) when no such series exists, so
	// callers can fall back to per-occurrence fields during the migration window.
	FindByID(ctx context.Context, id string) (*choreapp.ChoreSeries, error)
	Create(ctx context.Context, series choreapp.ChoreSeries) (choreapp.ChoreSeries, error)
	Update(ctx context.Context, series choreapp.ChoreSeries) error
	SetRotationCursor(ctx context.Context, seriesID string, userID string) error
	MarkDeleted(ctx context.Context, seriesID string) error
	SetEligibleAssignees(ctx context.Context, seriesID string, userIDs []string) error
	GetEligibleAssignees(ctx context.Context, seriesID string) ([]string, error)
}

type SQLiteChoreSeriesRepository struct {
	database queryConnection
}

func NewChoreSeriesRepository(database *sql.DB) *SQLiteChoreSeriesRepository {
	return &SQLiteChoreSeriesRepository{database: database}
}

func (repository *SQLiteChoreSeriesRepository) FindByID(ctx context.Context, id string) (*choreapp.ChoreSeries, error) {
	var series choreapp.ChoreSeries
	err := repository.database.QueryRowContext(ctx,
		fmt.Sprintf("SELECT %s FROM chore_series WHERE id = ?", choreSeriesColumns), id,
	).Scan(
		&series.ID, &series.Name, &series.Description, &series.CreatedByUserID, &series.CategoryID,
		&series.DueTime,
		&series.RecurrenceType, &series.RecurrenceValue, &series.RecurOnComplete, &series.RecurrenceUntil, &series.RecurrenceCount,
		&series.RotationCursorUserID, &series.DeletedAt,
		&series.CreatedAt, &series.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding chore series by id: %w", err)
	}

	assignees, err := repository.GetEligibleAssignees(ctx, series.ID)
	if err != nil {
		return nil, err
	}
	series.EligibleAssignees = assignees
	return &series, nil
}

func (repository *SQLiteChoreSeriesRepository) Create(ctx context.Context, series choreapp.ChoreSeries) (choreapp.ChoreSeries, error) {
	if series.ID == "" {
		series.ID = uuid.New().String()
	}
	now := time.Now()
	series.CreatedAt = now
	series.UpdatedAt = now
	if series.RecurrenceType == "" {
		series.RecurrenceType = choredomain.RecurrenceNone
	}

	_, err := repository.database.ExecContext(ctx,
		`INSERT INTO chore_series (id, name, description, created_by_user_id, category_id,
			due_time,
			recurrence_type, recurrence_value, recur_on_complete, recurrence_until, recurrence_count,
			rotation_cursor_user_id, deleted_at,
			created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		series.ID, series.Name, series.Description, series.CreatedByUserID, series.CategoryID,
		series.DueTime,
		series.RecurrenceType, series.RecurrenceValue, series.RecurOnComplete, series.RecurrenceUntil, series.RecurrenceCount,
		series.RotationCursorUserID, series.DeletedAt,
		series.CreatedAt, series.UpdatedAt,
	)
	if err != nil {
		return choreapp.ChoreSeries{}, fmt.Errorf("creating chore series: %w", err)
	}
	return series, nil
}

func (repository *SQLiteChoreSeriesRepository) Update(ctx context.Context, series choreapp.ChoreSeries) error {
	series.UpdatedAt = time.Now()
	_, err := repository.database.ExecContext(ctx,
		`UPDATE chore_series SET name = ?, description = ?, category_id = ?,
			due_time = ?,
			recurrence_type = ?, recurrence_value = ?, recur_on_complete = ?, recurrence_until = ?, recurrence_count = ?,
			rotation_cursor_user_id = ?, deleted_at = ?,
			updated_at = ?
		WHERE id = ?`,
		series.Name, series.Description, series.CategoryID,
		series.DueTime,
		series.RecurrenceType, series.RecurrenceValue, series.RecurOnComplete, series.RecurrenceUntil, series.RecurrenceCount,
		series.RotationCursorUserID, series.DeletedAt,
		series.UpdatedAt, series.ID,
	)
	if err != nil {
		return fmt.Errorf("updating chore series: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreSeriesRepository) SetRotationCursor(ctx context.Context, seriesID string, userID string) error {
	_, err := repository.database.ExecContext(ctx,
		"UPDATE chore_series SET rotation_cursor_user_id = ?, updated_at = ? WHERE id = ?",
		userID, time.Now(), seriesID,
	)
	if err != nil {
		return fmt.Errorf("setting rotation cursor: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreSeriesRepository) MarkDeleted(ctx context.Context, seriesID string) error {
	_, err := repository.database.ExecContext(ctx,
		"UPDATE chore_series SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		time.Now(), time.Now(), seriesID,
	)
	if err != nil {
		return fmt.Errorf("marking series deleted: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreSeriesRepository) SetEligibleAssignees(ctx context.Context, seriesID string, userIDs []string) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		if _, err := connection.ExecContext(ctx, "DELETE FROM chore_series_eligible_assignees WHERE series_id = ?", seriesID); err != nil {
			return err
		}
		for _, userID := range userIDs {
			if _, err := connection.ExecContext(ctx, "INSERT INTO chore_series_eligible_assignees (series_id,user_id) VALUES (?,?)", seriesID, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (repository *SQLiteChoreSeriesRepository) GetEligibleAssignees(ctx context.Context, seriesID string) ([]string, error) {
	rows, err := repository.database.QueryContext(ctx,
		"SELECT user_id FROM chore_series_eligible_assignees WHERE series_id = ? ORDER BY user_id",
		seriesID,
	)
	if err != nil {
		return nil, fmt.Errorf("finding series eligible assignees: %w", err)
	}
	defer cleanup.Close(rows)

	var userIDs []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("scanning series eligible assignee: %w", err)
		}
		userIDs = append(userIDs, userID)
	}
	return userIDs, rows.Err()
}

func (repository *SQLiteChoreSeriesRepository) FindAll(ctx context.Context) ([]choreapp.ChoreSeries, error) {
	rows, err := repository.database.QueryContext(ctx, "SELECT id FROM chore_series ORDER BY name COLLATE NOCASE,id")
	if err != nil {
		return nil, err
	}
	identifiers := []string{}
	for rows.Next() {
		var identifier string
		if err := rows.Scan(&identifier); err != nil {
			cleanup.Close(rows)
			return nil, err
		}
		identifiers = append(identifiers, identifier)
	}
	if err := rows.Err(); err != nil {
		cleanup.Close(rows)
		return nil, err
	}
	cleanup.Close(rows)
	result := []choreapp.ChoreSeries{}
	for _, identifier := range identifiers {
		definition, err := repository.FindByID(ctx, identifier)
		if err != nil {
			return nil, err
		}
		if definition != nil {
			result = append(result, *definition)
		}
	}
	return result, nil
}
