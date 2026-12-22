package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/google/uuid"
)

type SQLiteChoreRepository struct {
	database queryConnection
}

func NewChoreRepository(database *sql.DB) *SQLiteChoreRepository {
	return &SQLiteChoreRepository{database: database}
}

func (repository *SQLiteChoreRepository) FindByID(ctx context.Context, id string) (choreapp.Chore, error) {
	var chore choreapp.Chore
	err := repository.database.QueryRowContext(ctx,
		fmt.Sprintf("SELECT %s %s WHERE c.id = ?", choreSelectColumns, choreJoin), id,
	).Scan(
		&chore.ID, &chore.Name, &chore.Description, &chore.CreatedByUserID, &chore.CategoryID,
		&chore.AssignedToUserID, &chore.LastAssignedIndex,
		&chore.DueDate, &chore.DueTime,
		&chore.RecurrenceType, &chore.RecurrenceValue, &chore.RecurOnComplete, &chore.SeriesID,
		&chore.RecurrenceUntil, &chore.RecurrenceCount,
		&chore.Status, &chore.CompletedAt, &chore.CompletedByUserID, &chore.ResolvedAt, &chore.ResolvedByUserID,
		&chore.CreatedAt, &chore.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return choreapp.Chore{}, choreapp.ErrChoreNotFound
	}
	if err != nil {
		return choreapp.Chore{}, fmt.Errorf("finding chore by id: %w", err)
	}
	return chore, nil
}

// As of migration 016 the recurrence rule lives in chore_series, not on chores.
// Reads LEFT JOIN the series and project the rule fields back into the same
// column order the model scans, so the rest of the code is unaffected by the
// normalization. choreColumnNames is the bare list for the OnlyNextPerSeries
// subquery wrapper.
const choreSelectColumns = `c.id AS id, c.name AS name, c.description AS description,
		c.created_by_user_id AS created_by_user_id, c.category_id AS category_id,
		c.assigned_to_user_id AS assigned_to_user_id, c.last_assigned_index AS last_assigned_index,
		c.due_date AS due_date, c.due_time AS due_time,
		COALESCE(cs.recurrence_type, 'none') AS recurrence_type,
		COALESCE(cs.recurrence_value, '') AS recurrence_value,
		COALESCE(cs.recur_on_complete, 0) AS recur_on_complete,
		c.series_id AS series_id,
		cs.recurrence_until AS recurrence_until, cs.recurrence_count AS recurrence_count,
		c.status AS status, c.completed_at AS completed_at, c.completed_by_user_id AS completed_by_user_id,
		c.resolved_at AS resolved_at, c.resolved_by_user_id AS resolved_by_user_id,
		c.created_at AS created_at, c.updated_at AS updated_at`

const choreColumnNames = `id, name, description, created_by_user_id, category_id,
		assigned_to_user_id, last_assigned_index, due_date, due_time,
		recurrence_type, recurrence_value, recur_on_complete, series_id,
		recurrence_until, recurrence_count, status, completed_at, completed_by_user_id, resolved_at, resolved_by_user_id,
		created_at, updated_at`

const choreJoin = `FROM chores c LEFT JOIN chore_series cs ON cs.id = c.series_id`

func choreConditions(filter choreapp.ChoreFilter) (string, []any) {
	where := "WHERE 1=1"
	var args []any
	add := func(condition string, values ...any) {
		where += " AND " + condition
		args = append(args, values...)
	}
	if !filter.IncludeHistory {
		add("cs.deleted_at IS NULL")
		add("c.status IN ('pending','overdue','completed')")
	}
	if filter.HistoryOnly {
		add("(c.status IN ('completed','skipped','superseded') OR cs.deleted_at IS NOT NULL)")
	}
	if filter.SeriesID != nil {
		add("c.series_id = ?", *filter.SeriesID)
	}
	if filter.AfterID != "" {
		add("(COALESCE(c.resolved_at,c.created_at),c.id) < (SELECT COALESCE(resolved_at,created_at),id FROM chores WHERE id=?)", filter.AfterID)
	}
	if filter.Status != nil {
		add("c.status = ?", *filter.Status)
	}
	if len(filter.Statuses) > 0 {
		add("c.status IN ("+placeholders(len(filter.Statuses))+")", textArguments(filter.Statuses)...)
	}
	if len(filter.RecurrenceTypes) > 0 {
		add("COALESCE(cs.recurrence_type, 'none') IN ("+placeholders(len(filter.RecurrenceTypes))+")", textArguments(filter.RecurrenceTypes)...)
	}
	if filter.AssignedToUser != nil {
		add("c.assigned_to_user_id = ?", *filter.AssignedToUser)
	}
	if filter.CategoryID != nil {
		add("c.category_id = ?", *filter.CategoryID)
	}
	if filter.DueBefore != nil {
		add("c.due_date <= ?", *filter.DueBefore)
	}
	if filter.DueAfter != nil {
		add("c.due_date >= ?", *filter.DueAfter)
	}
	return where, args
}

func placeholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func textArguments[T ~string](values []T) []any {
	arguments := make([]any, len(values))
	for index, value := range values {
		arguments[index] = string(value)
	}
	return arguments
}

func choreOrdering(order choreapp.ChoreOrder) (string, error) {
	switch order {
	case "", choreapp.OrderDueDate:
		return "due_date ASC NULLS LAST, name ASC", nil
	case choreapp.OrderCompleted:
		return "completed_at DESC NULLS LAST, name ASC", nil
	case choreapp.OrderHistory:
		return "COALESCE(c.resolved_at,c.created_at) DESC,c.id DESC", nil
	default:
		return "", fmt.Errorf("unknown chore ordering: %q", order)
	}
}

func (repository *SQLiteChoreRepository) FindAll(ctx context.Context, filter choreapp.ChoreFilter) ([]choreapp.Chore, error) {
	where, args := choreConditions(filter)
	orderBy, err := choreOrdering(filter.OrderBy)
	if err != nil {
		return nil, err
	}

	var query string
	if filter.OnlyNextPerSeries {
		query = fmt.Sprintf(
			`SELECT %s FROM (
				SELECT %s,
					ROW_NUMBER() OVER (PARTITION BY COALESCE(c.series_id, c.id) ORDER BY c.due_date ASC NULLS LAST) AS _rn
				%s %s
			) WHERE _rn = 1
			ORDER BY %s`,
			choreColumnNames, choreSelectColumns, choreJoin, where, orderBy,
		)
	} else {
		query = fmt.Sprintf("SELECT %s %s %s ORDER BY %s", choreSelectColumns, choreJoin, where, orderBy)
	}

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", filter.Limit)
	}

	rows, err := repository.database.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding chores: %w", err)
	}
	defer cleanup.Close(rows)

	return scanChores(rows)
}

func (repository *SQLiteChoreRepository) Create(ctx context.Context, chore choreapp.Chore) (choreapp.Chore, error) {
	if chore.ID == "" {
		chore.ID = uuid.New().String()
	}
	now := time.Now()
	chore.CreatedAt = now
	chore.UpdatedAt = now
	if chore.Status == "" {
		chore.Status = choredomain.StatusPending
	}
	if chore.RecurrenceType == "" {
		chore.RecurrenceType = choredomain.RecurrenceNone
	}

	// The recurrence rule lives in chore_series (migration 016); only occurrence
	// state is stored here. series_id has a foreign key, so the series row must
	// already exist when it is non-null.
	_, err := repository.database.ExecContext(ctx,
		`INSERT INTO chores (id, name, description, created_by_user_id, category_id,
			assigned_to_user_id, last_assigned_index,
			due_date, due_time, series_id,
			status, completed_at, completed_by_user_id,
			created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		chore.ID, chore.Name, chore.Description, chore.CreatedByUserID, chore.CategoryID,
		chore.AssignedToUserID, chore.LastAssignedIndex,
		chore.DueDate, chore.DueTime, chore.SeriesID,
		chore.Status, chore.CompletedAt, chore.CompletedByUserID,
		chore.CreatedAt, chore.UpdatedAt,
	)
	if err != nil {
		return choreapp.Chore{}, fmt.Errorf("creating chore: %w", err)
	}
	return chore, nil
}

func (repository *SQLiteChoreRepository) Update(ctx context.Context, chore choreapp.Chore) error {
	chore.UpdatedAt = time.Now()
	_, err := repository.database.ExecContext(ctx,
		`UPDATE chores SET name = ?, description = ?, category_id = ?,
			assigned_to_user_id = ?, last_assigned_index = ?,
			due_date = ?, due_time = ?, series_id = ?,
			status = ?, completed_at = ?, completed_by_user_id = ?, resolved_at = ?, resolved_by_user_id = ?,
			updated_at = ?
		WHERE id = ?`,
		chore.Name, chore.Description, chore.CategoryID,
		chore.AssignedToUserID, chore.LastAssignedIndex,
		chore.DueDate, chore.DueTime, chore.SeriesID,
		chore.Status, chore.CompletedAt, chore.CompletedByUserID, chore.ResolvedAt, chore.ResolvedByUserID,
		chore.UpdatedAt, chore.ID,
	)
	if err != nil {
		return fmt.Errorf("updating chore: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreRepository) Delete(ctx context.Context, id string) error {
	_, err := repository.database.ExecContext(ctx, "DELETE FROM chores WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting chore: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreRepository) FindOverdueChores(ctx context.Context, now time.Time) ([]choreapp.Chore, error) {
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Add(24 * time.Hour)

	rows, err := repository.database.QueryContext(ctx,
		fmt.Sprintf(`SELECT %s %s
		WHERE cs.deleted_at IS NULL AND c.status IN ('pending', 'overdue') AND c.due_date IS NOT NULL AND c.due_date < ?
		ORDER BY c.due_date ASC`, choreSelectColumns, choreJoin),
		endOfToday,
	)
	if err != nil {
		return nil, fmt.Errorf("finding overdue chores: %w", err)
	}
	defer cleanup.Close(rows)

	candidates, err := scanChores(rows)
	if err != nil {
		return nil, err
	}

	var overdue []choreapp.Chore
	for _, chore := range candidates {
		if choredomain.IsOverdue(chore.DueDate, chore.DueTime, now) {
			overdue = append(overdue, chore)
		}
	}
	return overdue, nil
}

// MarkOverdue flips a chore to overdue only if it is still pending. The
// status guard makes the call idempotent so a chore already marked overdue is
// left untouched (no needless updated_at churn).
func (repository *SQLiteChoreRepository) MarkOverdue(ctx context.Context, choreID string) error {
	_, err := repository.database.ExecContext(ctx,
		"UPDATE chores SET status = 'overdue', updated_at = ? WHERE id = ? AND status = 'pending'",
		time.Now(), choreID,
	)
	if err != nil {
		return fmt.Errorf("marking chore overdue: %w", err)
	}
	return nil
}

func (repository *SQLiteChoreRepository) FindDueToday(ctx context.Context) ([]choreapp.Chore, error) {
	today := time.Now().Truncate(24 * time.Hour)
	tomorrow := today.Add(24 * time.Hour)

	rows, err := repository.database.QueryContext(ctx,
		fmt.Sprintf(`SELECT %s %s
		WHERE cs.deleted_at IS NULL AND c.due_date >= ? AND c.due_date < ? AND c.status = 'pending'
		ORDER BY c.due_date ASC`, choreSelectColumns, choreJoin),
		today, tomorrow,
	)
	if err != nil {
		return nil, fmt.Errorf("finding chores due today: %w", err)
	}
	defer cleanup.Close(rows)

	return scanChores(rows)
}

func (repository *SQLiteChoreRepository) CountByStatusAndUser(ctx context.Context, status choredomain.Status, userID string) (int, error) {
	var count int
	err := repository.database.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM chores WHERE status = ? AND assigned_to_user_id = ?",
		status, userID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting chores: %w", err)
	}
	return count, nil
}

func (repository *SQLiteChoreRepository) SetEligibleAssignees(ctx context.Context, choreID string, userIDs []string) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		if _, err := connection.ExecContext(ctx, "DELETE FROM chore_eligible_assignees WHERE chore_id = ?", choreID); err != nil {
			return err
		}
		for _, userID := range userIDs {
			if _, err := connection.ExecContext(ctx, "INSERT INTO chore_eligible_assignees (chore_id,user_id) VALUES (?,?)", choreID, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (repository *SQLiteChoreRepository) GetEligibleAssignees(ctx context.Context, choreID string) ([]string, error) {
	rows, err := repository.database.QueryContext(ctx,
		"SELECT user_id FROM chore_eligible_assignees WHERE chore_id = ? ORDER BY user_id",
		choreID,
	)
	if err != nil {
		return nil, fmt.Errorf("finding eligible assignees: %w", err)
	}
	defer cleanup.Close(rows)

	var userIDs []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("scanning eligible assignee: %w", err)
		}
		userIDs = append(userIDs, userID)
	}
	return userIDs, rows.Err()
}

// Reserve one slot for the current task. Migration duplicates do not consume a slot.
func (repository *SQLiteChoreRepository) CountBySeries(ctx context.Context, seriesID string) (int, error) {
	var count int
	err := repository.database.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM chores WHERE series_id = ? AND status != 'superseded'", seriesID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting chores by series: %w", err)
	}
	return count, nil
}

func scanChores(rows *sql.Rows) ([]choreapp.Chore, error) {
	var chores []choreapp.Chore
	for rows.Next() {
		var chore choreapp.Chore
		if err := rows.Scan(
			&chore.ID, &chore.Name, &chore.Description, &chore.CreatedByUserID, &chore.CategoryID,
			&chore.AssignedToUserID, &chore.LastAssignedIndex,
			&chore.DueDate, &chore.DueTime,
			&chore.RecurrenceType, &chore.RecurrenceValue, &chore.RecurOnComplete, &chore.SeriesID,
			&chore.RecurrenceUntil, &chore.RecurrenceCount,
			&chore.Status, &chore.CompletedAt, &chore.CompletedByUserID, &chore.ResolvedAt, &chore.ResolvedByUserID,
			&chore.CreatedAt, &chore.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning chore: %w", err)
		}
		chores = append(chores, chore)
	}
	return chores, rows.Err()
}

func (repository *SQLiteChoreRepository) ReminderChores(ctx context.Context) ([]choreapp.Chore, error) {
	return repository.FindAll(ctx, choreapp.ChoreFilter{Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue}})
}
