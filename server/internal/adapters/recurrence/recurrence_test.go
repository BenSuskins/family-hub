package recurrence_test

import (
	"reflect"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

func TestRecurrenceRoundTrip(t *testing.T) {
	for value, config := range map[string]choredomain.RecurrenceConfig{
		`{}`: {},
		`{"interval":2,"days":["monday","friday"]}`: {Interval: 2, Days: []string{"monday", "friday"}},
		`{"interval":1,"day_of_month":31}`:          {Interval: 1, DayOfMonth: 31},
		`{"interval":5,"unit":"weeks"}`:             {Interval: 5, Unit: "weeks"},
	} {
		parsed, err := recurrence.Parse(value)
		if err != nil || !reflect.DeepEqual(parsed, config) {
			t.Errorf("Parse(%s) = %+v, %v, want %+v", value, parsed, err, config)
		}
		formatted, err := recurrence.Format(config)
		if err != nil || formatted != value {
			t.Errorf("Format(%+v) = %s, %v, want %s", config, formatted, err, value)
		}
	}
}

func TestParseReadsOnlyValidRules(t *testing.T) {
	if config, err := recurrence.Parse(""); err != nil || !reflect.DeepEqual(config, choredomain.RecurrenceConfig{}) {
		t.Errorf("empty rule: %+v, %v", config, err)
	}
	if _, err := recurrence.Parse("{"); err == nil {
		t.Error("invalid rule was accepted")
	}
}
