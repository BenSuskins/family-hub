package upkeep

import (
	"errors"
	"strings"
	"testing"
)

func TestNextDueCountsFromTheDayItWasDone(t *testing.T) {
	for _, test := range []struct {
		done   string
		months int
		want   string
	}{
		{"2026-12-27", 12, "2027-12-27"},
		{"2026-08-31", 6, "2027-02-28"},
		{"2027-08-31", 6, "2028-02-29"},
		{"2028-02-29", 12, "2029-02-28"},
		{"2026-11-30", 3, "2027-02-28"},
		{"2026-12-27", 0, ""},
	} {
		got, err := Job{RepeatMonths: test.months}.NextDue(test.done)
		if err != nil || got != test.want {
			t.Errorf("%s + %d months = %q, %v; want %q", test.done, test.months, got, err, test.want)
		}
	}
}

func TestNormalizeJob(t *testing.T) {
	valid := Job{Name: " Boiler service ", Due: "2027-01-08", RepeatMonths: 12, CostPence: 9500, Contact: " Sam "}
	job, err := valid.Normalize()
	if err != nil || job.Name != "Boiler service" || job.Contact != "Sam" {
		t.Fatalf("got %+v, %v", job, err)
	}
	for name, change := range map[string]func(*Job){
		"blank name":      func(job *Job) { job.Name = " " },
		"long contact":    func(job *Job) { job.Contact = strings.Repeat("a", 101) },
		"bad date":        func(job *Job) { job.Due = "2027-02-30" },
		"negative repeat": func(job *Job) { job.RepeatMonths = -1 },
		"negative cost":   func(job *Job) { job.CostPence = -1 },
	} {
		job := valid
		change(&job)
		if _, err := job.Normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestValidateEntry(t *testing.T) {
	for _, test := range []struct {
		entry Entry
		valid bool
	}{
		{Entry{ID: "a", DoneOn: "2026-12-27"}, true},
		{Entry{ID: "a", DoneOn: "2026-12-28"}, false},
		{Entry{DoneOn: "2026-12-27"}, false},
		{Entry{ID: "a", DoneOn: "yesterday"}, false},
		{Entry{ID: "a", DoneOn: "2026-12-27", CostPence: -1}, false},
	} {
		if err := test.entry.Validate("2026-12-27"); (err == nil) != test.valid {
			t.Errorf("%+v: got %v", test.entry, err)
		}
	}
}
