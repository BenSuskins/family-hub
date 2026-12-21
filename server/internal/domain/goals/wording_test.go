package goals

import "testing"

func TestTargetText(t *testing.T) {
	tests := []struct {
		goal Goal
		want string
	}{
		{Goal{Cadence: Weekly, Measure: Count, Repeating: true, Target: 3, Unit: "runs"}, "3 runs every week"},
		{Goal{Cadence: Annual, Measure: Count, Target: 12, Unit: "books"}, "12 books in a year"},
		{Goal{Cadence: Annual, Measure: Value, Target: 5000, Unit: "£"}, "aiming for £5000"},
		{Goal{Cadence: Monthly, Measure: Milestones, Target: 1}, "1 step"},
		{Goal{Cadence: Monthly, Measure: Milestones, Repeating: true, Target: 4}, "4 steps every month"},
		{Goal{Cadence: Weekly, Measure: Done, Repeating: true, Target: 1}, "every week"},
		{Goal{Cadence: Weekly, Measure: Done, Target: 1}, ""},
	}
	for _, test := range tests {
		if got := test.goal.TargetText(); got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}
