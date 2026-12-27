package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/repository"
)

const defaultTimezone = "Europe/London"

var errHomeRecord = errors.New("decode home information")

// homeTimezone returns the time zone saved for the home, or "" when none is saved.
func homeTimezone(ctx context.Context, settings repository.SettingsRepository) (string, error) {
	value, err := settings.Get(ctx, "home_info")
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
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

func HouseholdLocation(ctx context.Context, settings repository.SettingsRepository) (*time.Location, error) {
	name, err := homeTimezone(ctx, settings)
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = defaultTimezone
	}
	return time.LoadLocation(name)
}
