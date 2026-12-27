// Package storedsettings reads and writes the household settings that are kept as JSON records.
package storedsettings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	homeSetting           = "home_info"
	binScheduleSetting    = "bin_schedule"
	choreRemindersSetting = "chore_reminders"

	defaultTimezone = "Europe/London"
)

// Store keeps text values by key. Load reports whether the key has a value.
type Store interface {
	Load(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string) error
}

var errHomeRecord = errors.New("decode home information")

// homeTimezone returns the time zone saved for the home, or "" when none is saved.
func homeTimezone(ctx context.Context, settings Store) (string, error) {
	value, found, err := settings.Load(ctx, homeSetting)
	if err != nil || !found {
		return "", err
	}
	var home struct {
		Timezone string `json:"timezone"`
	}
	if err := json.Unmarshal([]byte(value), &home); err != nil {
		return "", fmt.Errorf("%w: %w", errHomeRecord, err)
	}
	return home.Timezone, nil
}
