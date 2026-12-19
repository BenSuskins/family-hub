package chores

import (
	"testing"
	"time"
)

func TestCalculateNextDueDate_None(t *testing.T) {
	chore := Schedule{
		RecurrenceType: RecurrenceNone,
	}
	result, err := CalculateNextDueDate(chore, time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil, got %v", result)
	}
}

func TestCalculateNextDueDate_Daily(t *testing.T) {
	tests := []struct {
		name            string
		recurrenceValue string
		recurOnComplete bool
		dueDate         time.Time
		completedAt     time.Time
		expectedDate    time.Time
	}{
		{
			name:            "daily default interval",
			recurrenceValue: `{}`,
			recurOnComplete: true,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 16, 10, 0, 0, 0, time.UTC),
		},
		{
			name:            "every 3 days",
			recurrenceValue: `{"interval": 3}`,
			recurOnComplete: true,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 18, 10, 0, 0, 0, time.UTC),
		},
		{
			name:            "daily fixed schedule from due date",
			recurrenceValue: `{"interval": 1}`,
			recurOnComplete: false,
			dueDate:         time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			completedAt:     time.Date(2025, 1, 16, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 16, 10, 0, 0, 0, time.UTC),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dueDate := test.dueDate
			chore := Schedule{
				RecurrenceType:  RecurrenceDaily,
				RecurrenceValue: test.recurrenceValue,
				RecurOnComplete: test.recurOnComplete,
			}
			if !dueDate.IsZero() {
				chore.DueDate = &dueDate
			}

			result, err := CalculateNextDueDate(chore, test.completedAt)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatalf("expected non-nil result")
			}

			if !result.Equal(test.expectedDate) {
				t.Errorf("expected %v, got %v", test.expectedDate, *result)
			}
		})
	}
}

func TestCalculateNextDueDate_Weekly(t *testing.T) {
	tests := []struct {
		name            string
		recurrenceValue string
		completedAt     time.Time
		expectedDate    time.Time
	}{
		{
			name:            "weekly default",
			recurrenceValue: `{}`,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 22, 10, 0, 0, 0, time.UTC),
		},
		{
			name:            "specific days",
			recurrenceValue: `{"days": ["monday", "friday"]}`,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 17, 10, 0, 0, 0, time.UTC),
		},
		{
			name:            "following Monday",
			recurrenceValue: `{"days": ["monday"]}`,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 20, 10, 0, 0, 0, time.UTC),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chore := Schedule{
				RecurrenceType:  RecurrenceWeekly,
				RecurrenceValue: test.recurrenceValue,
				RecurOnComplete: true,
			}

			result, err := CalculateNextDueDate(chore, test.completedAt)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatalf("expected non-nil result")
			}

			if !result.Equal(test.expectedDate) {
				t.Errorf("expected %v, got %v", test.expectedDate, *result)
			}
		})
	}
}

func TestCalculateNextDueDate_Monthly(t *testing.T) {
	chore := Schedule{
		RecurrenceType:  RecurrenceMonthly,
		RecurrenceValue: `{"interval": 1}`,
		RecurOnComplete: true,
	}
	completedAt := time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC)

	result, err := CalculateNextDueDate(chore, completedAt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatalf("expected non-nil result")
	}

	expected := time.Date(2025, 2, 15, 10, 0, 0, 0, time.UTC)
	if !result.Equal(expected) {
		t.Errorf("expected %v, got %v", expected, *result)
	}
}

func TestCalculateNextDueDate_Custom(t *testing.T) {
	tests := []struct {
		name            string
		recurrenceValue string
		completedAt     time.Time
		expectedDate    time.Time
	}{
		{
			name:            "every 5 days",
			recurrenceValue: `{"interval": 5, "unit": "days"}`,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 20, 10, 0, 0, 0, time.UTC),
		},
		{
			name:            "every 2 weeks",
			recurrenceValue: `{"interval": 2, "unit": "weeks"}`,
			completedAt:     time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC),
			expectedDate:    time.Date(2025, 1, 29, 10, 0, 0, 0, time.UTC),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			chore := Schedule{
				RecurrenceType:  RecurrenceCustom,
				RecurrenceValue: test.recurrenceValue,
				RecurOnComplete: true,
			}

			result, err := CalculateNextDueDate(chore, test.completedAt)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result == nil {
				t.Fatalf("expected non-nil result")
			}

			if !result.Equal(test.expectedDate) {
				t.Errorf("expected %v, got %v", test.expectedDate, *result)
			}
		})
	}
}

func TestAdvanceMonthly_Overflow(t *testing.T) {
	tests := []struct {
		name       string
		from       time.Time
		interval   int
		dayOfMonth int
		want       time.Time
	}{
		{
			name:     "jan 31 plus one month clamps to feb 28 (non-leap)",
			from:     time.Date(2025, time.January, 31, 9, 0, 0, 0, time.UTC),
			interval: 1,
			want:     time.Date(2025, time.February, 28, 9, 0, 0, 0, time.UTC),
		},
		{
			name:     "jan 31 plus one month clamps to feb 29 (leap)",
			from:     time.Date(2024, time.January, 31, 9, 0, 0, 0, time.UTC),
			interval: 1,
			want:     time.Date(2024, time.February, 29, 9, 0, 0, 0, time.UTC),
		},
		{
			name:     "mar 31 plus one month clamps to apr 30",
			from:     time.Date(2025, time.March, 31, 9, 0, 0, 0, time.UTC),
			interval: 1,
			want:     time.Date(2025, time.April, 30, 9, 0, 0, 0, time.UTC),
		},
		{
			name:     "jan 15 plus one month stays feb 15 (no skip)",
			from:     time.Date(2025, time.January, 15, 9, 0, 0, 0, time.UTC),
			interval: 1,
			want:     time.Date(2025, time.February, 15, 9, 0, 0, 0, time.UTC),
		},
		{
			name:       "day_of_month 31 in february clamps, never skips to march",
			from:       time.Date(2025, time.January, 15, 9, 0, 0, 0, time.UTC),
			interval:   1,
			dayOfMonth: 31,
			want:       time.Date(2025, time.February, 28, 9, 0, 0, 0, time.UTC),
		},
		{
			name:     "december plus one month rolls year",
			from:     time.Date(2025, time.December, 10, 9, 0, 0, 0, time.UTC),
			interval: 1,
			want:     time.Date(2026, time.January, 10, 9, 0, 0, 0, time.UTC),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := RecurrenceConfig{Interval: test.interval, DayOfMonth: test.dayOfMonth}
			got := AdvanceToNextOccurrence(test.from, RecurrenceMonthly, config)
			if !got.Equal(test.want) {
				t.Errorf("AdvanceToNextOccurrence(%v) = %v, want %v", test.from, got, test.want)
			}
		})
	}
}

func TestAdvanceWeekly_MultiDayWithInterval(t *testing.T) {
	config := RecurrenceConfig{Interval: 2, Days: []string{"monday", "thursday"}}
	cursor := time.Date(2025, time.January, 6, 8, 0, 0, 0, time.UTC) // Monday

	want := []time.Time{
		time.Date(2025, time.January, 9, 8, 0, 0, 0, time.UTC),  // Thu, same fortnight
		time.Date(2025, time.January, 20, 8, 0, 0, 0, time.UTC), // Mon, +1 week gap
		time.Date(2025, time.January, 23, 8, 0, 0, 0, time.UTC), // Thu
		time.Date(2025, time.February, 3, 8, 0, 0, 0, time.UTC), // Mon, +1 week gap
	}

	for i, w := range want {
		cursor = AdvanceToNextOccurrence(cursor, RecurrenceWeekly, config)
		if !cursor.Equal(w) {
			t.Fatalf("occurrence %d = %v (%s), want %v (%s)", i, cursor, cursor.Weekday(), w, w.Weekday())
		}
	}
}

func TestAdvanceWeekly_SingleDayWithInterval(t *testing.T) {
	config := RecurrenceConfig{Interval: 2, Days: []string{"monday"}}
	from := time.Date(2025, time.January, 6, 8, 0, 0, 0, time.UTC) // Monday
	got := AdvanceToNextOccurrence(from, RecurrenceWeekly, config)
	want := time.Date(2025, time.January, 20, 8, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
