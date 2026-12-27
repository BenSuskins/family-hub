// Package recurrence reads and writes the JSON form of a chore's repeat rule.
package recurrence

import (
	"encoding/json"
	"fmt"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

type record struct {
	Interval   int      `json:"interval,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	Days       []string `json:"days,omitempty"`
	DayOfMonth int      `json:"day_of_month,omitempty"`
}

// Parse reads an empty value as a rule with no settings.
func Parse(value string) (choredomain.RecurrenceConfig, error) {
	if value == "" {
		return choredomain.RecurrenceConfig{}, nil
	}
	var rule record
	if err := json.Unmarshal([]byte(value), &rule); err != nil {
		return choredomain.RecurrenceConfig{}, fmt.Errorf("parsing recurrence config: %w", err)
	}
	return choredomain.RecurrenceConfig(rule), nil
}

func Format(config choredomain.RecurrenceConfig) (string, error) {
	encoded, err := json.Marshal(record(config))
	if err != nil {
		return "", fmt.Errorf("writing recurrence config: %w", err)
	}
	return string(encoded), nil
}
