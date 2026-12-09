package chores_test

import (
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/domain/chores"
)

func TestIsOverdue(t *testing.T) {
	now := time.Date(2025, 6, 15, 14, 30, 0, 0, time.UTC)
	today := time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1)
	tomorrow := today.AddDate(0, 0, 1)
	earlier, equal, later, invalid := "10:00", "14:30", "16:00", "not a time"

	tests := []struct {
		name string
		date *time.Time
		at   *string
		want bool
	}{
		{"yesterday without a time", &yesterday, nil, true},
		{"today without a time", &today, nil, false},
		{"earlier today", &today, &earlier, true},
		{"at the deadline", &today, &equal, false},
		{"later today", &today, &later, false},
		{"today with an invalid legacy time", &today, &invalid, false},
		{"tomorrow", &tomorrow, nil, false},
		{"no due date", nil, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := chores.IsOverdue(tc.date, tc.at, now); got != tc.want {
				t.Errorf("IsOverdue() = %v, want %v", got, tc.want)
			}
		})
	}
}
