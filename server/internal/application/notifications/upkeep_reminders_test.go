package notifications_test

import (
	"context"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type upkeepFake struct {
	schedule app.UpkeepSchedule
	location *time.Location
}

func (fake upkeepFake) UpkeepSchedule(context.Context) (app.UpkeepSchedule, error) {
	return fake.schedule, nil
}

func (fake upkeepFake) HouseholdLocation(context.Context) (*time.Location, error) {
	return fake.location, nil
}

type upkeepDevicesFake struct {
	checkInDevicesFake
	slot int
}

func (fake *upkeepDevicesFake) Claim(ctx context.Context, device, date string, slot int, now time.Time) (string, error) {
	fake.slot = slot
	return fake.checkInDevicesFake.Claim(ctx, device, date, 3, now)
}

func TestUpkeepRemindersNameWhatIsDueNowAndWhatIsComing(t *testing.T) {
	location, err := time.LoadLocation("Europe/London")
	assert.NoError(t, err)
	jobs := []app.UpkeepJob{{Name: "Test smoke alarms", Due: "2026-12-27"}, {Name: "Boiler service", Due: "2027-01-10"}, {Name: "Car MOT", Due: "2027-01-10"}, {Name: "Clear the gutters", Due: "2027-01-11"}}
	morning := time.Date(2026, 12, 27, 9, 0, 0, 0, location)
	for _, test := range []struct {
		name    string
		at      time.Time
		enabled bool
		want    string
	}{
		{"both", morning, true, "Test smoke alarms due today. Boiler service, Car MOT due on Sun 10 Jan."},
		{"only coming", morning.AddDate(0, 0, 1), true, "Clear the gutters due on Mon 11 Jan."},
		{"nothing", morning.AddDate(0, 0, 2), true, ""},
		{"too early", morning.Add(-time.Second), true, ""},
		{"too late", morning.Add(5 * time.Minute), true, ""},
		{"turned off", morning, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			devices := &upkeepDevicesFake{checkInDevicesFake: checkInDevicesFake{devices: []app.Device{{ID: "phone"}}, states: map[string]string{}}}
			sender := &checkInSenderFake{bodies: map[string]string{}}
			service := app.NewUpkeepReminderService(upkeepFake{app.UpkeepSchedule{Enabled: test.enabled, LeadDays: 14, Jobs: jobs}, location}, devices, sender)
			for range 2 {
				assert.NoError(t, service.Check(context.Background(), test.at))
			}
			if sender.bodies["phone"] != test.want || len(sender.sent) > 1 {
				t.Fatalf("sent %d times: %q", len(sender.sent), sender.bodies["phone"])
			}
			// Slots 0 to 3 belong to chores, bins and goal check-ins.
			if test.want != "" && devices.slot != 4 {
				t.Fatalf("slot %d", devices.slot)
			}
		})
	}
}
