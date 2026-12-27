package storedsettings

import (
	"context"
	"encoding/json"
	"time"

	"github.com/bensuskins/family-hub/internal/application/notifications"
)

func loadChoreReminders(ctx context.Context, settings Store) (notifications.ChoreSettings, error) {
	record := struct {
		Enabled  bool      `json:"enabled"`
		Times    [2]string `json:"times"`
		Timezone string    `json:"timezone"`
	}{Times: [2]string{"10:00", "16:30"}, Timezone: defaultTimezone}
	value, found, err := settings.Load(ctx, choreRemindersSetting)
	if found {
		err = json.Unmarshal([]byte(value), &record)
	}
	if err != nil {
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

func ChoreTimezone(settings Store) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		reminders, err := loadChoreReminders(ctx, settings)
		return reminders.Timezone, err
	}
}

// SaveChoreSettings stores when chore reminders are sent. The time zone belongs to the home.
func (config *ReminderConfig) SaveChoreSettings(ctx context.Context, enabled bool, times []string) error {
	value, err := json.Marshal(struct {
		Enabled bool     `json:"enabled"`
		Times   []string `json:"times"`
	}{Enabled: enabled, Times: times})
	if err != nil {
		return err
	}
	return config.settings.Set(ctx, choreRemindersSetting, string(value))
}
