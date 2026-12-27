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
		forecasts, err := service.forecastTask(ctx, task, now, start, end)
		if err != nil {
			return nil, err
		}
		result = append(result, forecasts...)
	}
	return result, nil
}

func (service *ChoreService) forecastTask(ctx context.Context, task Chore, now, start, end time.Time) ([]Chore, error) {
	candidates, err := service.findCandidates(ctx, task.ID, service.loadSeries(ctx, task.SeriesID))
	if err != nil {
		return nil, err
	}
	remaining, err := service.remainingOccurrences(ctx, task)
	if err != nil {
		return nil, err
	}
	date, err := service.nextTaskDate(task, now)
	if err != nil {
		return nil, err
	}
	config, err := service.parseRecurrence(task.RecurrenceValue)
	if err != nil {
		return nil, err
	}
	var forecasts []Chore
	owner := task.AssignedToUserID
	index := task.LastAssignedIndex
	for iteration := 0; iteration < remaining && date != nil; iteration++ {
		if dateAfter(*date, end) || pastRecurrenceEnd(task, *date) {
			break
		}
		if len(candidates) > 0 {
			index = choredomain.RotationStart(candidates, owner, index)
			selected := candidates[index]
			owner = &selected
		}
		if !dateAfter(start, *date) {
			forecasts = append(forecasts, forecastChore(task, date, owner))
		}
		next := choredomain.AdvanceToNextOccurrence(*date, task.RecurrenceType, config)
		if !next.After(*date) {
			break
		}
		date = &next
	}
	return forecasts, nil
}

func (service *ChoreService) remainingOccurrences(ctx context.Context, task Chore) (int, error) {
	if task.RecurrenceCount == nil || task.SeriesID == nil {
		return choredomain.MaxExpansionIterations, nil
	}
	count, err := service.choreRepo.CountBySeries(ctx, *task.SeriesID)
	if err != nil {
		return 0, err
	}
	return min(*task.RecurrenceCount-count, choredomain.MaxExpansionIterations), nil
}

// dateAfter compares calendar dates and ignores the time of day.
func dateAfter(date, other time.Time) bool {
	return date.Format("2006-01-02") > other.Format("2006-01-02")
}

func pastRecurrenceEnd(task Chore, date time.Time) bool {
	return task.RecurrenceUntil != nil && dateAfter(date, *task.RecurrenceUntil)
}

func forecastChore(task Chore, date *time.Time, owner *string) Chore {
	forecast := task
	forecast.ID = fmt.Sprintf("forecast:%s:%s", task.ID, date.Format("2006-01-02"))
	forecast.Name = task.Name + " (provisional)"
	forecast.DueDate = date
	forecast.AssignedToUserID = owner
	forecast.IsForecast = true
	forecast.Status = choredomain.StatusPending
	return forecast
}

func (service *ChoreService) DueTasks(ctx context.Context, now time.Time) (today, overdue []Chore, err error) {
	today = []Chore{}
	overdue = []Chore{}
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
