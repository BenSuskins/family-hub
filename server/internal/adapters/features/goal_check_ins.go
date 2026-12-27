package features

import (
	"context"
	"time"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	"github.com/bensuskins/family-hub/internal/application/notifications"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
)

// GoalCheckIns adapts goals to the reminder ports.
type GoalCheckIns struct {
	goals    *goalapp.Service
	location func(context.Context) (*time.Location, error)
}

func NewGoalCheckIns(goals *goalapp.Service, location func(context.Context) (*time.Location, error)) GoalCheckIns {
	return GoalCheckIns{goals: goals, location: location}
}

func (g GoalCheckIns) HouseholdLocation(ctx context.Context) (*time.Location, error) {
	return g.location(ctx)
}

func (g GoalCheckIns) CheckInSchedule(ctx context.Context, userID string) (notifications.GoalCheckInSchedule, error) {
	preferences, err := g.goals.Preferences(ctx, userID)
	return notifications.GoalCheckInSchedule{
		Enabled: preferences.CheckInEnabled,
		Weekday: preferences.CheckInWeekday,
		Time:    preferences.CheckInTime,
	}, err
}

func (g GoalCheckIns) CheckInGoals(ctx context.Context, userID string) ([]notifications.CheckInGoal, error) {
	goals, clock, err := g.goals.List(ctx, false)
	if err != nil {
		return nil, err
	}
	result := []notifications.CheckInGoal{}
	for _, goal := range goals {
		period := goal.Periods[len(goal.Periods)-1]
		if goal.Paused || !goal.AssignedTo(userID) || !period.Open(clock.Now, clock.Location) {
			continue
		}
		result = append(
			result,
			notifications.CheckInGoal{
				Title:    goal.Title,
				Progress: goalProgressText(goal, period),
				Complete: period.State == goaldomain.Completed,
			},
		)
	}
	return result, nil
}

func goalProgressText(goal goaldomain.Goal, period goaldomain.Period) string {
	switch goal.Measure {
	case goaldomain.Done:
		return ""
	case goaldomain.Value:
		return goaldomain.AmountText(
			period.Progress,
			goal.Unit,
		) + ", aiming for " + goaldomain.AmountText(
			period.Target,
			goal.Unit,
		)
	case goaldomain.Count, goaldomain.Milestones:
		fallthrough
	default:
		return goaldomain.AmountText(period.Progress, "") + " of " + goaldomain.AmountText(period.Target, goal.Unit)
	}
}
