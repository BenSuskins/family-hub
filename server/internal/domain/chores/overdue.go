package chores

import "time"

func IsOverdue(dueDate *time.Time, dueTime *string, now time.Time) bool {
	if dueDate == nil {
		return false
	}

	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dueDay := time.Date(dueDate.Year(), dueDate.Month(), dueDate.Day(), 0, 0, 0, 0, now.Location())

	if dueDay.Before(startOfToday) {
		return true
	}

	if dueDay.Equal(startOfToday) && dueTime != nil {
		parsed, err := time.Parse("15:04", *dueTime)
		if err != nil {
			return false
		}
		dueAt := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, now.Location())
		return now.After(dueAt)
	}

	return false
}
