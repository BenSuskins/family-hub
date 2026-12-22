package services

import (
	"context"
	"time"

	"github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/repository"
)

type ReminderConfig struct{ settings repository.SettingsRepository }

func NewReminderConfig(settings repository.SettingsRepository) *ReminderConfig {
	return &ReminderConfig{settings: settings}
}

func (config *ReminderConfig) ChoreSettings(ctx context.Context) (notifications.ChoreSettings, error) {
	loaded, err := LoadChoreReminders(ctx, config.settings)
	return notifications.ChoreSettings{Enabled: loaded.Enabled, Times: loaded.Times, Timezone: loaded.Timezone}, err
}

func (config *ReminderConfig) BinSchedule(ctx context.Context) (notifications.BinSchedule, error) {
	loaded, err := LoadBinSchedule(ctx, config.settings)
	schedule := notifications.BinSchedule{Enabled: loaded.Enabled}
	for _, item := range loaded.Collections {
		schedule.Collections = append(schedule.Collections, notifications.BinCollection{Date: item.Date, Name: item.Name})
	}
	return schedule, err
}

func (config *ReminderConfig) HouseholdLocation(ctx context.Context) (*time.Location, error) {
	return HouseholdLocation(ctx, config.settings)
}
