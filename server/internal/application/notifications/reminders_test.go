package notifications_test

import (
	"context"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
)

type reminderConfigFake struct{}

func (reminderConfigFake) ChoreSettings(context.Context) (app.ChoreSettings, error) {
	return app.ChoreSettings{Enabled: true, Times: [2]string{"10:00", "16:30"}, Timezone: "UTC"}, nil
}

type reminderChoresFake struct{}

func (reminderChoresFake) ReminderChores(context.Context) ([]app.ReminderChore, error) {
	return []app.ReminderChore{{ID: "chore", Name: "Bins"}}, nil
}

type reminderDevicesFake struct{ events []string }

func (r *reminderDevicesFake) Devices(context.Context) ([]app.Device, error) {
	return []app.Device{{ID: "device"}}, nil
}

func (r *reminderDevicesFake) Claim(context.Context, string, string, int, time.Time) (string, error) {
	r.events = append(r.events, "claim")
	return "delivery", nil
}

func (r *reminderDevicesFake) Finish(context.Context, string, bool) error {
	r.events = append(r.events, "finish")
	return nil
}

func (r *reminderDevicesFake) Invalidate(context.Context, app.Device) error {
	return nil
}
func (r *reminderDevicesFake) Prune(context.Context, string) error { return nil }

type reminderSenderFake struct{ devices *reminderDevicesFake }

func (r reminderSenderFake) Send(_ context.Context, _ app.Device, _ app.ChoreReminderSummary, _ string, _ time.Time) error {
	r.devices.events = append(r.devices.events, "send")
	return nil
}

func TestChoreReminderClaimsBeforeSending(t *testing.T) {
	devices := &reminderDevicesFake{}
	service := app.NewChoreReminderService(reminderConfigFake{}, reminderChoresFake{}, devices, reminderSenderFake{devices}, nil)
	err := service.Check(context.Background(), time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	if err != nil || len(devices.events) != 3 || devices.events[0] != "claim" || devices.events[1] != "send" || devices.events[2] != "finish" {
		t.Fatalf("events=%v err=%v", devices.events, err)
	}
}
