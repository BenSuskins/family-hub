package features

import (
	"context"
	"time"

	"github.com/bensuskins/family-hub/internal/application/notifications"
	upkeepapp "github.com/bensuskins/family-hub/internal/application/upkeep"
)

// UpkeepReminders adapts home upkeep to the reminder port.
type UpkeepReminders struct {
	upkeep   *upkeepapp.Service
	location func(context.Context) (*time.Location, error)
}

func NewUpkeepReminders(upkeep *upkeepapp.Service, location func(context.Context) (*time.Location, error)) UpkeepReminders {
	return UpkeepReminders{upkeep: upkeep, location: location}
}

func (adapter UpkeepReminders) HouseholdLocation(ctx context.Context) (*time.Location, error) {
	return adapter.location(ctx)
}

func (adapter UpkeepReminders) UpkeepSchedule(ctx context.Context) (notifications.UpkeepSchedule, error) {
	book, err := adapter.upkeep.Book(ctx)
	schedule := notifications.UpkeepSchedule{Enabled: book.Reminders.Enabled, LeadDays: book.Reminders.LeadDays}
	for _, job := range book.Jobs {
		schedule.Jobs = append(schedule.Jobs, notifications.UpkeepJob{Name: job.Name, Due: job.Due})
	}
	return schedule, err
}
