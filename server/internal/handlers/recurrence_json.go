package handlers

import (
	"encoding/json"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

type recurrenceConfigJSON struct {
	Interval   int      `json:"interval,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	Days       []string `json:"days,omitempty"`
	DayOfMonth int      `json:"day_of_month,omitempty"`
}

func buildRecurrenceValueFrom(recurrenceType choredomain.RecurrenceType, interval int, days []string, dayOfMonth int, unit string) string {
	if recurrenceType == choredomain.RecurrenceNone || recurrenceType == choredomain.RecurrenceDaily {
		return ""
	}

	config := recurrenceConfigJSON{Interval: interval}
	if config.Interval == 0 {
		config.Interval = 1
	}

	switch recurrenceType {
	case choredomain.RecurrenceWeekly:
		config.Days = days
	case choredomain.RecurrenceMonthly:
		if dayOfMonth >= 1 && dayOfMonth <= 31 {
			config.DayOfMonth = dayOfMonth
		}
	case choredomain.RecurrenceCustom:
		config.Unit = unit
		if config.Unit == "" {
			config.Unit = "days"
		}
	case choredomain.RecurrenceNone, choredomain.RecurrenceDaily, choredomain.RecurrenceCalendar:
	}

	encoded, err := json.Marshal(config)
	if err != nil {
		return ""
	}
	return string(encoded)
}
