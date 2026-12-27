package sqlite

import (
	"context"
	"database/sql"
	"time"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	"github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/cleanup"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/google/uuid"
)

// QueueAssignment adds a notification for each of the person's devices.
// Assigning the goal again replaces the earlier notification.
func (g *goalTransaction) QueueAssignment(ctx context.Context, assignment goalapp.Assignment) error {
	devices := []string{}
	err := g.each(
		ctx,
		`SELECT id FROM notification_devices WHERE user_id=?`,
		[]any{assignment.UserID},
		func(rows *sql.Rows) error {
			var id string
			err := rows.Scan(&id)
			devices = append(devices, id)
			return err
		},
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
	rows, err := g.database.QueryContext(
		ctx,
		`SELECT q.id,q.expires_at,g.id,g.title,g.period,g.measure,g.repeating,g.target,g.unit,COALESCE(u.name,''),d.id,d.user_id,d.token,d.environment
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
	)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	result := []notifications.GoalAssignment{}
	for rows.Next() {
		var item notifications.GoalAssignment
		var goal goaldomain.Goal
		var expires int64
		if err := rows.Scan(
			&item.DeliveryID,
			&expires,
			&item.GoalID,
			&item.Title,
			&goal.Cadence,
			&goal.Measure,
			&goal.Repeating,
			&goal.Target,
			&goal.Unit,
			&item.AssignedBy,
			&item.Device.ID,
			&item.Device.UserID,
			&item.Device.Token,
			&item.Device.Environment,
		); err != nil {
			return nil, err
		}
		item.Expires, item.Target = time.Unix(expires, 0), goal.TargetText()
		result = append(result, item)
	}
	return result, rows.Err()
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
