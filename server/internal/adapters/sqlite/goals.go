package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/georgysavva/scany/v2/sqlscan"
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
	err := sqlscan.Get(
		ctx,
		g.database,
		&preferences,
		`SELECT check_in_enabled,check_in_weekday,check_in_time,notify_when_assigned FROM goal_preferences WHERE user_id=?`,
		userID,
	)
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
	var records []struct {
		goaldomain.Goal
		CreatedUnix int64
	}
	if err := sqlscan.Select(
		ctx,
		g.connection,
		&records,
		`SELECT g.id,g.title,g.notes,g.period AS cadence,g.measure,g.repeating,g.target,g.start_value,g.unit,g.flower,g.paused,g.archived,COALESCE(g.created_by_user_id,'') AS created_by_user_id,g.created_at AS created_unix
		FROM goals g WHERE`+goalFilter+`ORDER BY g.created_at,g.rowid`,
		filter...,
	); err != nil {
		return nil, err
	}
	goals := make([]goaldomain.Goal, len(records))
	positions := map[string]int{}
	for index, record := range records {
		goals[index] = record.Goal
		goals[index].CreatedAt = time.Unix(record.CreatedUnix, 0).UTC()
		positions[record.ID] = index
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
	var assignees []struct{ GoalID, UserID string }
	err := sqlscan.Select(
		ctx,
		g.connection,
		&assignees,
		`SELECT a.goal_id,a.user_id FROM goal_assignees a JOIN goals g ON g.id=a.goal_id WHERE`+goalFilter+`ORDER BY a.rowid`,
		filter...,
	)
	for _, assignee := range assignees {
		goal := &goals[positions[assignee.GoalID]]
		goal.AssigneeIDs = append(goal.AssigneeIDs, assignee.UserID)
	}
	return err
}

func (g *goalTransaction) addMilestones(
	ctx context.Context,
	goals []goaldomain.Goal,
	positions map[string]int,
	filter []any,
) error {
	var milestones []struct {
		goaldomain.Milestone
		GoalID string
	}
	err := sqlscan.Select(
		ctx,
		g.connection,
		&milestones,
		`SELECT m.goal_id,m.id,m.title FROM goal_milestones m JOIN goals g ON g.id=m.goal_id WHERE`+goalFilter+`ORDER BY m.position`,
		filter...,
	)
	for _, milestone := range milestones {
		goal := &goals[positions[milestone.GoalID]]
		goal.Milestones = append(goal.Milestones, milestone.Milestone)
	}
	return err
}

func (g *goalTransaction) addPeriods(
	ctx context.Context,
	goals []goaldomain.Goal,
	positions map[string]int,
	filter []any,
	entriesFrom string,
) error {
	var records []struct {
		goaldomain.Period
		CompletedUnix *int64
	}
	if err := sqlscan.Select(
		ctx,
		g.connection,
		&records,
		`SELECT p.id,p.goal_id,p.start_date AS start,p.end_date AS end,p.target,p.start_value,p.progress,p.state,p.completed_at AS completed_unix FROM goal_periods p JOIN goals g ON g.id=p.goal_id WHERE`+goalFilter+`ORDER BY p.start_date`,
		filter...,
	); err != nil {
		return err
	}
	type location struct{ goal, period int }
	periods := map[string]location{}
	for _, record := range records {
		if record.CompletedUnix != nil {
			completed := time.Unix(*record.CompletedUnix, 0).UTC()
			record.CompletedAt = &completed
		}
		position := positions[record.GoalID]
		periods[record.ID] = location{position, len(goals[position].Periods)}
		goals[position].Periods = append(goals[position].Periods, record.Period)
	}

	var entries []goalEntryRecord
	err := sqlscan.Select(
		ctx,
		g.connection,
		&entries,
		`SELECT `+goalEntryColumns+` FROM goal_entries e JOIN goal_periods p ON p.id=e.period_id JOIN goals g ON g.id=p.goal_id WHERE`+goalFilter+`AND p.end_date>=? ORDER BY e.rowid`,
		append(filter, entriesFrom)...,
	)
	for _, entry := range entries {
		position := periods[entry.PeriodID]
		period := &goals[position.goal].Periods[position.period]
		period.Entries = append(period.Entries, entry.entry())
	}
	return err
}

const goalEntryColumns = `e.id,e.period_id,COALESCE(e.user_id,'') AS user_id,e.amount,COALESCE(e.milestone_id,'') AS milestone_id,e.created_at AS created_unix`

type goalEntryRecord struct {
	goaldomain.Entry
	CreatedUnix int64
}

func (g goalEntryRecord) entry() goaldomain.Entry {
	entry := g.Entry
	entry.CreatedAt = time.Unix(g.CreatedUnix, 0).UTC()
	return entry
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
	var saved []string
	if err := sqlscan.Select(
		ctx,
		g.connection,
		&saved,
		`SELECT id FROM goal_milestones WHERE goal_id=?`,
		goal.ID,
	); err != nil {
		return err
	}
	removed := slices.DeleteFunc(saved, func(id string) bool {
		return slices.ContainsFunc(
			goal.Milestones,
			func(milestone goaldomain.Milestone) bool { return milestone.ID == id },
		)
	})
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
	var record goalEntryRecord
	err := sqlscan.Get(ctx, g.connection, &record, `SELECT `+goalEntryColumns+` FROM goal_entries e WHERE e.id=?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return goaldomain.Entry{}, false, nil
	}
	return record.entry(), err == nil, err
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
