package sqlite

import (
	"context"
	"database/sql"
	"time"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	"github.com/bensuskins/family-hub/internal/application/notifications"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

// QueueAssignment adds a notification for each of the person's devices.
// Assigning the goal again replaces the earlier notification.
func (g *goalTransaction) QueueAssignment(ctx context.Context, assignment goalapp.Assignment) error {
	var devices []string
	err := sqlscan.Select(
		ctx,
		g.connection,
		&devices,
		`SELECT id FROM notification_devices WHERE user_id=?`,
		assignment.UserID,
	)
	if err != nil {
		return err
	}
	for _, device := range devices {
		if _, err := g.connection.ExecContext(
			ctx,
			`INSERT INTO goal_assignment_deliveries (id,goal_id,user_id,device_id,assigned_by_user_id,expires_at) VALUES (?,?,?,?,NULLIF(?,''),?)
			ON CONFLICT(goal_id,device_id) DO UPDATE SET id=excluded.id, user_id=excluded.user_id, assigned_by_user_id=excluded.assigned_by_user_id, state='pending', lease_until=0, expires_at=excluded.expires_at`,
			uuid.NewString(),
			assignment.GoalID,
			assignment.UserID,
			device,
			assignment.AssignedByUserID,
			assignment.Expires.Unix(),
		); err != nil {
			return err
		}
	}
	return nil
}

type GoalAssignmentRepository struct{ database *sql.DB }

func NewGoalAssignmentRepository(database *sql.DB) *GoalAssignmentRepository {
	return &GoalAssignmentRepository{database: database}
}

// Pending checks everything again, because the goal, the person's choice or
// the device can change after the notification was queued.
func (g *GoalAssignmentRepository) Pending(ctx context.Context, now time.Time) ([]notifications.GoalAssignment, error) {
	var records []struct {
		notifications.GoalAssignment
		Goal        goaldomain.Goal
		ExpiresUnix int64
	}
	if err := sqlscan.Select(
		ctx,
		g.database,
		&records,
		`SELECT q.id AS delivery_id,q.expires_at AS expires_unix,g.id AS goal_id,g.title,COALESCE(u.name,'') AS assigned_by,
			g.period AS "goal.cadence",g.measure AS "goal.measure",g.repeating AS "goal.repeating",g.target AS "goal.target",g.unit AS "goal.unit",
			d.id AS "device.id",d.user_id AS "device.user_id",d.token AS "device.token",d.environment AS "device.environment"
		FROM goal_assignment_deliveries q
		JOIN goals g ON g.id=q.goal_id AND g.archived=0
		JOIN goal_assignees a ON a.goal_id=q.goal_id AND a.user_id=q.user_id
		JOIN notification_devices d ON d.id=q.device_id AND d.user_id=q.user_id
		LEFT JOIN users u ON u.id=q.assigned_by_user_id
		LEFT JOIN goal_preferences p ON p.user_id=q.user_id
		WHERE q.expires_at>? AND COALESCE(p.notify_when_assigned,1)=1
		AND (q.state IN ('pending','retry') OR (q.state='sending' AND q.lease_until<=?))
		AND (d.api_token_hash IS NULL OR EXISTS(SELECT 1 FROM api_tokens t WHERE t.token_hash=d.api_token_hash AND (t.expires_at IS NULL OR t.expires_at > CURRENT_TIMESTAMP)))
		ORDER BY q.rowid`,
		now.Unix(),
		now.Unix(),
	); err != nil {
		return nil, err
	}
	assignments := make([]notifications.GoalAssignment, len(records))
	for index, record := range records {
		assignments[index] = record.GoalAssignment
		assignments[index].Expires = time.Unix(record.ExpiresUnix, 0)
		assignments[index].Target = record.Goal.TargetText()
	}
	return assignments, nil
}

func (g *GoalAssignmentRepository) Claim(ctx context.Context, id string, now time.Time) (bool, error) {
	result, err := g.database.ExecContext(
		ctx,
		`UPDATE goal_assignment_deliveries SET state='sending',lease_until=? WHERE id=? AND (state IN ('pending','retry') OR (state='sending' AND lease_until<=?))`,
		now.Add(time.Minute).Unix(),
		id,
		now.Unix(),
	)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}

func (g *GoalAssignmentRepository) Finish(ctx context.Context, id string, state notifications.DeliveryState) error {
	_, err := g.database.ExecContext(ctx, `UPDATE goal_assignment_deliveries SET state=? WHERE id=?`, state, id)
	return err
}

func (g *GoalAssignmentRepository) Prune(ctx context.Context, before time.Time) error {
	_, err := g.database.ExecContext(ctx, `DELETE FROM goal_assignment_deliveries WHERE expires_at<=?`, before.Unix())
	return err
}
