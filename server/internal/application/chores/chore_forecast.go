package chores

import (
	"context"
	"fmt"
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

func (service *ChoreService) Forecast(ctx context.Context, start, end time.Time) ([]Chore, error) {
	result := []Chore{}
	now, err := service.householdNow(ctx)
	if err != nil {
		return nil, err
	}
	tasks, err := service.choreRepo.FindAll(ctx, ChoreFilter{Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue}})
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		if task.RecurOnComplete || task.RecurrenceType == choredomain.RecurrenceNone || task.DueDate == nil {
			continue
		}
		candidates, err := service.findCandidates(ctx, task.ID, service.loadSeries(ctx, task.SeriesID))
		if err != nil {
			return nil, err
		}
		remaining := choredomain.MaxExpansionIterations
		if task.RecurrenceCount != nil && task.SeriesID != nil {
			count, err := service.choreRepo.CountBySeries(ctx, *task.SeriesID)
			if err != nil {
				return nil, err
			}
			remaining = *task.RecurrenceCount - count
		}
		date, err := nextTaskDate(task, now)
		if err != nil {
			return nil, err
		}
		config, err := choredomain.ParseConfig(task.RecurrenceValue)
		if err != nil {
			return nil, err
		}
		owner := task.AssignedToUserID
		index := task.LastAssignedIndex
		for iteration := 0; iteration < remaining && iteration < choredomain.MaxExpansionIterations && date != nil; iteration++ {
			if date.Format("2006-01-02") > end.Format("2006-01-02") {
				break
			}
			if task.RecurrenceUntil != nil && date.Format("2006-01-02") > task.RecurrenceUntil.Format("2006-01-02") {
				break
			}
			if len(candidates) > 0 {
				index = choredomain.RotationStart(candidates, owner, index)
				selected := candidates[index]
				owner = &selected
			}
			if date.Format("2006-01-02") >= start.Format("2006-01-02") {
				forecast := task
				forecast.ID = fmt.Sprintf("forecast:%s:%s", task.ID, date.Format("2006-01-02"))
				forecast.Name = task.Name + " (provisional)"
				forecast.DueDate = date
				forecast.AssignedToUserID = owner
				forecast.IsForecast = true
				forecast.Status = choredomain.StatusPending
				result = append(result, forecast)
			}
			next := choredomain.AdvanceToNextOccurrence(*date, task.RecurrenceType, config)
			if !next.After(*date) {
				break
			}
			date = &next
		}
	}
	return result, nil
}

func (service *ChoreService) DueTasks(ctx context.Context) (today, overdue []Chore, err error) {
	today = []Chore{}
	overdue = []Chore{}
	now, err := service.householdNow(ctx)
	if err != nil {
		return nil, nil, err
	}
	tasks, err := service.choreRepo.FindAll(ctx, ChoreFilter{Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue}})
	if err != nil {
		return nil, nil, err
	}
	for _, task := range tasks {
		if task.Status == choredomain.StatusOverdue || choredomain.IsOverdue(task.DueDate, task.DueTime, now) {
			task.Status = choredomain.StatusOverdue
			overdue = append(overdue, task)
		} else if task.DueDate == nil || task.DueDate.Format("2006-01-02") == now.Format("2006-01-02") {
			today = append(today, task)
		}
	}
	return today, overdue, nil
}
