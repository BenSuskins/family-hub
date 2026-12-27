package services

import (
	"context"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	"github.com/bensuskins/family-hub/internal/application/notifications"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

type storedReminderChores interface {
	ReminderChores(context.Context) ([]choreapp.Chore, error)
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
			Overdue: chore.Status == choredomain.StatusOverdue, Completed: chore.Status == choredomain.StatusCompleted,
		})
	}
	return result, nil
}

type storedReminderPeople interface {
	List(context.Context) ([]userapp.User, error)
}

type ReminderPeople struct{ source storedReminderPeople }

func NewReminderPeople(source storedReminderPeople) ReminderPeople { return ReminderPeople{source} }

func (adapter ReminderPeople) ReminderPeople(ctx context.Context) ([]notifications.ReminderPerson, error) {
	people, err := adapter.source.List(ctx)
	if err != nil {
		return nil, err
	}
	var result []notifications.ReminderPerson
	for _, person := range people {
		result = append(result, notifications.ReminderPerson{ID: person.ID, Name: person.Name})
	}
	return result, nil
}
