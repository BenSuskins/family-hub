package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/repository"
)

func loadChoreReminders(ctx context.Context, settings repository.SettingsRepository) (notifications.ChoreSettings, error) {
	record := struct {
		Enabled  bool      `json:"enabled"`
		Times    [2]string `json:"times"`
		Timezone string    `json:"timezone"`
	}{Times: [2]string{"10:00", "16:30"}, Timezone: defaultTimezone}
	value, err := settings.Get(ctx, "chore_reminders")
	if err == nil {
		err = json.Unmarshal([]byte(value), &record)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return notifications.ChoreSettings(record), err
	}
	timezone, err := homeTimezone(ctx, settings)
	if timezone != "" {
		record.Timezone = timezone
	}
	if err == nil {
		_, err = time.LoadLocation(record.Timezone)
	}
	return notifications.ChoreSettings(record), err
}

func ChoreTimezone(settings repository.SettingsRepository) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		reminders, err := loadChoreReminders(ctx, settings)
		return reminders.Timezone, err
	}
}
