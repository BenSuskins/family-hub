package storedsettings

import (
	"context"
	"time"

	"github.com/bensuskins/family-hub/internal/application/notifications"
)

type ReminderConfig struct{ settings Store }

func NewReminderConfig(settings Store) *ReminderConfig {
	return &ReminderConfig{settings: settings}
}

func (r *ReminderConfig) ChoreSettings(ctx context.Context) (notifications.ChoreSettings, error) {
	return loadChoreReminders(ctx, r.settings)
}

func (r *ReminderConfig) BinSchedule(ctx context.Context) (notifications.BinSchedule, error) {
	loaded, err := NewBinSchedule(r.settings).Load(ctx)
	schedule := notifications.BinSchedule{Enabled: loaded.Enabled}
	for _, item := range loaded.Collections {
		schedule.Collections = append(
			schedule.Collections,
			notifications.BinCollection{Date: item.Date, Name: item.Name},
		)
	}
	return schedule, err
}

func (r *ReminderConfig) HouseholdLocation(ctx context.Context) (*time.Location, error) {
	name, err := homeTimezone(ctx, r.settings)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = defaultTimezone
	}
	return time.LoadLocation(name)
}
