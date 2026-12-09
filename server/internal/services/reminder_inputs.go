package services

import (
	"context"

	"github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/models"
)

type storedReminderChores interface {
	ReminderChores(context.Context) ([]models.Chore, error)
}

type ReminderChores struct{ source storedReminderChores }

func NewReminderChores(source storedReminderChores) ReminderChores { return ReminderChores{source} }

func (adapter ReminderChores) ReminderChores(ctx context.Context) ([]notifications.ReminderChore, error) {
	chores, err := adapter.source.ReminderChores(ctx)
	if err != nil {
		return nil, err
	}
	var result []notifications.ReminderChore
	for _, chore := range chores {
		result = append(result, notifications.ReminderChore{
			ID: chore.ID, Name: chore.Name, DueDate: chore.DueDate, AssignedToUserID: chore.AssignedToUserID,
			Overdue: chore.Status == models.ChoreStatusOverdue, Completed: chore.Status == models.ChoreStatusCompleted,
		})
	}
	return result, nil
}

type storedReminderPeople interface {
	FindAll(context.Context) ([]models.User, error)
}

type ReminderPeople struct{ source storedReminderPeople }

func NewReminderPeople(source storedReminderPeople) ReminderPeople { return ReminderPeople{source} }

func (adapter ReminderPeople) ReminderPeople(ctx context.Context) ([]notifications.ReminderPerson, error) {
	people, err := adapter.source.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	var result []notifications.ReminderPerson
	for _, person := range people {
		result = append(result, notifications.ReminderPerson{ID: person.ID, Name: person.Name})
	}
	return result, nil
}
