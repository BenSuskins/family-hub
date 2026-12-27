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

func TestCalculateNextDueDate(t *testing.T) {
	day := func(month time.Month, day int) time.Time {
		return time.Date(2025, month, day, 10, 0, 0, 0, time.UTC)
	}
	dueDate, completedAt := day(time.January, 15), day(time.January, 15)

	tests := []struct {
		name        string
		schedule    Schedule
		completedAt time.Time
		want        time.Time
	}{
		{"daily default interval", Schedule{RecurrenceType: RecurrenceDaily, RecurrenceValue: `{}`, RecurOnComplete: true}, completedAt, day(time.January, 16)},
		{"every 3 days", Schedule{RecurrenceType: RecurrenceDaily, RecurrenceValue: `{"interval": 3}`, RecurOnComplete: true}, completedAt, day(time.January, 18)},
		{"daily fixed schedule from due date", Schedule{RecurrenceType: RecurrenceDaily, RecurrenceValue: `{"interval": 1}`, DueDate: &dueDate}, day(time.January, 16), day(time.January, 16)},
		{"weekly default", Schedule{RecurrenceType: RecurrenceWeekly, RecurrenceValue: `{}`, RecurOnComplete: true}, completedAt, day(time.January, 22)},
		{"specific days", Schedule{RecurrenceType: RecurrenceWeekly, RecurrenceValue: `{"days": ["monday", "friday"]}`, RecurOnComplete: true}, completedAt, day(time.January, 17)},
		{"following Monday", Schedule{RecurrenceType: RecurrenceWeekly, RecurrenceValue: `{"days": ["monday"]}`, RecurOnComplete: true}, completedAt, day(time.January, 20)},
		{"monthly", Schedule{RecurrenceType: RecurrenceMonthly, RecurrenceValue: `{"interval": 1}`, RecurOnComplete: true}, completedAt, day(time.February, 15)},
		{"every 5 days", Schedule{RecurrenceType: RecurrenceCustom, RecurrenceValue: `{"interval": 5, "unit": "days"}`, RecurOnComplete: true}, completedAt, day(time.January, 20)},
		{"every 2 weeks", Schedule{RecurrenceType: RecurrenceCustom, RecurrenceValue: `{"interval": 2, "unit": "weeks"}`, RecurOnComplete: true}, completedAt, day(time.January, 29)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := CalculateNextDueDate(test.schedule, test.completedAt)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil || !got.Equal(test.want) {
				t.Errorf("got %v, want %v", got, test.want)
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
