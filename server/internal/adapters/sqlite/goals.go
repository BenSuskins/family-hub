package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	"github.com/bensuskins/family-hub/internal/cleanup"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
)

type GoalRepository struct{ database *sql.DB }

func NewGoalRepository(database *sql.DB) *GoalRepository {
	return &GoalRepository{database: database}
}

func (g *GoalRepository) Transact(ctx context.Context, operation func(goalapp.Transaction) error) error {
	return withTransaction(ctx, g.database, func(connection queryConnection) error {
		return operation(&goalTransaction{connection})
	})
}

func (g *GoalRepository) Preferences(ctx context.Context, userID string) (goaldomain.Preferences, bool, error) {
	var preferences goaldomain.Preferences
	err := g.database.QueryRowContext(ctx, `SELECT check_in_enabled,check_in_weekday,check_in_time,notify_when_assigned FROM goal_preferences WHERE user_id=?`, userID).
		Scan(&preferences.CheckInEnabled, &preferences.CheckInWeekday, &preferences.CheckInTime, &preferences.NotifyWhenAssigned)
	if errors.Is(err, sql.ErrNoRows) {
		return goaldomain.Preferences{}, false, nil
	}
	return preferences, err == nil, err
}

func (g *GoalRepository) SavePreferences(ctx context.Context, userID string, preferences goaldomain.Preferences) error {
	_, err := g.database.ExecContext(
		ctx,
		`INSERT INTO goal_preferences (user_id,check_in_enabled,check_in_weekday,check_in_time,notify_when_assigned) VALUES (?,?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET check_in_enabled=excluded.check_in_enabled, check_in_weekday=excluded.check_in_weekday, check_in_time=excluded.check_in_time, notify_when_assigned=excluded.notify_when_assigned`,
		userID,
		preferences.CheckInEnabled,
		preferences.CheckInWeekday,
		preferences.CheckInTime,
		preferences.NotifyWhenAssigned,
	)
	return err
}

type goalTransaction struct{ connection queryConnection }

// The filter takes the goal ID twice and then the archived flag.
const goalFilter = ` (?='' OR g.id=?) AND (g.archived=0 OR ?) `

func (g *goalTransaction) Find(ctx context.Context, query goalapp.Query) ([]goaldomain.Goal, error) {
	filter := []any{query.ID, query.ID, query.IncludeArchived}
	goals := []goaldomain.Goal{}
	positions := map[string]int{}
	err := g.each(
		ctx,
		`SELECT g.id,g.title,g.notes,g.period,g.measure,g.repeating,g.target,g.start_value,g.unit,g.flower,g.paused,g.archived,COALESCE(g.created_by_user_id,''),g.created_at
		FROM goals g WHERE`+goalFilter+`ORDER BY g.created_at,g.rowid`,
		filter,
		func(rows *sql.Rows) error {
			var goal goaldomain.Goal
			var created int64
			if err := rows.Scan(
				&goal.ID,
				&goal.Title,
				&goal.Notes,
				&goal.Cadence,
				&goal.Measure,
				&goal.Repeating,
				&goal.Target,
				&goal.StartValue,
				&goal.Unit,
				&goal.Flower,
				&goal.Paused,
				&goal.Archived,
				&goal.CreatedByUserID,
				&created,
			); err != nil {
				return err
			}
			goal.CreatedAt = time.Unix(created, 0).UTC()
			positions[goal.ID] = len(goals)
			goals = append(goals, goal)
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	if err := g.addAssignees(ctx, goals, positions, filter); err != nil {
		return nil, err
	}
	if err := g.addMilestones(ctx, goals, positions, filter); err != nil {
		return nil, err
	}
	if err := g.addPeriods(ctx, goals, positions, filter, query.EntriesFrom); err != nil {
		return nil, err
	}
	return goals, nil
}

func (g *goalTransaction) addAssignees(
	ctx context.Context,
	goals []goaldomain.Goal,
	positions map[string]int,
	filter []any,
) error {
	return g.each(
		ctx,
		`SELECT a.goal_id,a.user_id FROM goal_assignees a JOIN goals g ON g.id=a.goal_id WHERE`+goalFilter+`ORDER BY a.rowid`,
		filter,
		func(rows *sql.Rows) error {
			var goalID, userID string
			if err := rows.Scan(&goalID, &userID); err != nil {
				return err
			}
			goal := &goals[positions[goalID]]
			goal.AssigneeIDs = append(goal.AssigneeIDs, userID)
			return nil
		},
	)
}

func (g *goalTransaction) addMilestones(
	ctx context.Context,
	goals []goaldomain.Goal,
	positions map[string]int,
	filter []any,
) error {
	return g.each(
		ctx,
		`SELECT m.goal_id,m.id,m.title FROM goal_milestones m JOIN goals g ON g.id=m.goal_id WHERE`+goalFilter+`ORDER BY m.position`,
		filter,
		func(rows *sql.Rows) error {
			var goalID string
			var milestone goaldomain.Milestone
			if err := rows.Scan(&goalID, &milestone.ID, &milestone.Title); err != nil {
				return err
			}
			goal := &goals[positions[goalID]]
			goal.Milestones = append(goal.Milestones, milestone)
			return nil
		},
	)
}

func (g *goalTransaction) addPeriods(
	ctx context.Context,
	goals []goaldomain.Goal,
	positions map[string]int,
	filter []any,
	entriesFrom string,
) error {
	type location struct{ goal, period int }
	periods := map[string]location{}
	err := g.each(
		ctx,
		`SELECT p.id,p.goal_id,p.start_date,p.end_date,p.target,p.start_value,p.progress,p.state,p.completed_at FROM goal_periods p JOIN goals g ON g.id=p.goal_id WHERE`+goalFilter+`ORDER BY p.start_date`,
		filter,
		func(rows *sql.Rows) error {
			var period goaldomain.Period
			var completed sql.NullInt64
			if err := rows.Scan(
				&period.ID,
				&period.GoalID,
				&period.Start,
				&period.End,
				&period.Target,
				&period.StartValue,
				&period.Progress,
				&period.State,
				&completed,
			); err != nil {
				return err
			}
			if completed.Valid {
				value := time.Unix(completed.Int64, 0).UTC()
				period.CompletedAt = &value
			}
			position := positions[period.GoalID]
			periods[period.ID] = location{position, len(goals[position].Periods)}
			goals[position].Periods = append(goals[position].Periods, period)
			return nil
		},
	)
	if err != nil {
		return err
	}
	return g.each(
		ctx,
		`SELECT e.id,e.period_id,COALESCE(e.user_id,''),e.amount,COALESCE(e.milestone_id,''),e.created_at FROM goal_entries e JOIN goal_periods p ON p.id=e.period_id JOIN goals g ON g.id=p.goal_id WHERE`+goalFilter+`AND p.end_date>=? ORDER BY e.rowid`,
		append(filter, entriesFrom),
		func(rows *sql.Rows) error {
			entry, err := scanGoalEntry(rows)
			if err != nil {
				return err
			}
			position := periods[entry.PeriodID]
			period := &goals[position.goal].Periods[position.period]
			period.Entries = append(period.Entries, entry)
			return nil
		},
	)
}

func (g *goalTransaction) each(ctx context.Context, query string, arguments []any, scan func(*sql.Rows) error) error {
	rows, err := g.connection.QueryContext(ctx, query, arguments...)
	if err != nil {
		return err
	}
	defer cleanup.Close(rows)
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func scanGoalEntry(row interface{ Scan(...any) error }) (goaldomain.Entry, error) {
	var entry goaldomain.Entry
	var created int64
	err := row.Scan(&entry.ID, &entry.PeriodID, &entry.UserID, &entry.Amount, &entry.MilestoneID, &created)
	entry.CreatedAt = time.Unix(created, 0).UTC()
	return entry, err
}

func (g *goalTransaction) Insert(ctx context.Context, goal goaldomain.Goal) error {
	_, err := g.connection.ExecContext(
		ctx,
		`INSERT INTO goals (id,title,notes,period,measure,repeating,target,start_value,unit,flower,paused,archived,created_by_user_id,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),?)`,
		goal.ID,
		goal.Title,
		goal.Notes,
		goal.Cadence,
		goal.Measure,
		goal.Repeating,
		goal.Target,
		goal.StartValue,
		goal.Unit,
		goal.Flower,
		goal.Paused,
		goal.Archived,
		goal.CreatedByUserID,
		goal.CreatedAt.Unix(),
	)
	if err != nil {
		return err
	}
	return g.saveChildren(ctx, goal)
}

func (g *goalTransaction) Update(ctx context.Context, goal goaldomain.Goal) error {
	result, err := g.connection.ExecContext(
		ctx,
		`UPDATE goals SET title=?,notes=?,target=?,start_value=?,unit=?,flower=?,paused=?,archived=? WHERE id=?`,
		goal.Title,
		goal.Notes,
		goal.Target,
		goal.StartValue,
		goal.Unit,
		goal.Flower,
		goal.Paused,
		goal.Archived,
		goal.ID,
	)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return goaldomain.ErrNotFound
	}
	return g.saveChildren(ctx, goal)
}

func (g *goalTransaction) saveChildren(ctx context.Context, goal goaldomain.Goal) error {
	if _, err := g.connection.ExecContext(ctx, `DELETE FROM goal_assignees WHERE goal_id=?`, goal.ID); err != nil {
		return err
	}
	for _, userID := range goal.AssigneeIDs {
		if err := g.assign(ctx, goal.ID, userID); err != nil {
			return err
		}
	}
	if err := g.removeMilestones(ctx, goal); err != nil {
		return err
	}
	for position, milestone := range goal.Milestones {
		if _, err := g.connection.ExecContext(
			ctx,
			`INSERT INTO goal_milestones (id,goal_id,title,position) VALUES (?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title, position=excluded.position`,
			milestone.ID,
			goal.ID,
			milestone.Title,
			position,
		); err != nil {
			return err
		}
	}
	return nil
}

func (g *goalTransaction) assign(ctx context.Context, goalID, userID string) error {
	result, err := g.connection.ExecContext(
		ctx,
		`INSERT INTO goal_assignees (goal_id,user_id) SELECT ?,id FROM users WHERE id=?`,
		goalID,
		userID,
	)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return goaldomain.ErrUnknownPerson
	}
	return nil
}

// removeMilestones keeps the rows that remain: deleting a milestone deletes its progress.
func (g *goalTransaction) removeMilestones(ctx context.Context, goal goaldomain.Goal) error {
	kept := map[string]bool{}
	for _, milestone := range goal.Milestones {
		kept[milestone.ID] = true
	}
	removed := []string{}
	err := g.each(ctx, `SELECT id FROM goal_milestones WHERE goal_id=?`, []any{goal.ID}, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if !kept[id] {
			removed = append(removed, id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range removed {
		if _, err := g.connection.ExecContext(ctx, `DELETE FROM goal_milestones WHERE id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

func (g *goalTransaction) SavePeriod(ctx context.Context, period goaldomain.Period) error {
	var completed any
	if period.CompletedAt != nil {
		completed = period.CompletedAt.Unix()
	}
	_, err := g.connection.ExecContext(
		ctx,
		`INSERT INTO goal_periods (id,goal_id,start_date,end_date,target,start_value,progress,state,completed_at) VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET target=excluded.target, start_value=excluded.start_value, progress=excluded.progress, state=excluded.state, completed_at=excluded.completed_at`,
		period.ID,
		period.GoalID,
		period.Start,
		period.End,
		period.Target,
		period.StartValue,
		period.Progress,
		period.State,
		completed,
	)
	return err
}

func (g *goalTransaction) Entry(ctx context.Context, id string) (goaldomain.Entry, bool, error) {
	entry, err := scanGoalEntry(
		g.connection.QueryRowContext(
			ctx,
			`SELECT id,period_id,COALESCE(user_id,''),amount,COALESCE(milestone_id,''),created_at FROM goal_entries WHERE id=?`,
			id,
		),
	)
	if errors.Is(err, sql.ErrNoRows) {
		return goaldomain.Entry{}, false, nil
	}
	return entry, err == nil, err
}

func (g *goalTransaction) InsertEntry(ctx context.Context, entry goaldomain.Entry) error {
	_, err := g.connection.ExecContext(
		ctx,
		`INSERT INTO goal_entries (id,period_id,user_id,amount,milestone_id,created_at) VALUES (?,?,?,?,NULLIF(?,''),?)`,
		entry.ID,
		entry.PeriodID,
		entry.UserID,
		entry.Amount,
		entry.MilestoneID,
		entry.CreatedAt.Unix(),
	)
	return err
}

func (g *goalTransaction) DeleteEntry(ctx context.Context, id string) error {
	_, err := g.connection.ExecContext(ctx, `DELETE FROM goal_entries WHERE id=?`, id)
	return err
}
