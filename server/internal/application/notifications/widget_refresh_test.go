package notifications

import (
	"context"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type fakeWidgetDevices struct{ devices, invalid []Device }

func (f *fakeWidgetDevices) Register(_ context.Context, device Device) error {
	f.devices = append(f.devices, device)
	return nil
}
func (f *fakeWidgetDevices) Remove(context.Context, string, string) error { return nil }
func (f *fakeWidgetDevices) Devices(context.Context) ([]Device, error)    { return f.devices, nil }
func (f *fakeWidgetDevices) Invalidate(_ context.Context, device Device) error {
	f.invalid = append(f.invalid, device)
	return nil
}

type fakeWidgetSender struct {
	sent []string
	err  error
}

func (f *fakeWidgetSender) RefreshWidgets(_ context.Context, device Device) error {
	f.sent = append(f.sent, device.ID)
	return f.err
}

func TestWidgetPushesWaitForChangesToSettleAndKeepTheirDistance(t *testing.T) {
	start := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	now := start
	sender := &fakeWidgetSender{}
	service := NewWidgetRefreshService(
		&fakeWidgetDevices{devices: []Device{{ID: "phone"}, {ID: "tablet"}}},
		sender,
		nil,
		func() time.Time { return now },
	)
	check := func(after time.Duration, want int) {
		t.Helper()
		now = start.Add(after)
		assert.NoError(t, service.Check(context.Background()))
		if len(sender.sent) != want {
			t.Fatalf("after %s: sent %d, want %d", after, len(sender.sent), want)
		}
	}
	check(0, 0)
	service.HouseholdChanged()
	check(time.Minute, 0)
	service.HouseholdChanged()
	check(2*time.Minute, 0)
	check(3*time.Minute, 2)
	check(4*time.Minute, 2)
	// A change soon after a push waits for the gap to pass.
	service.HouseholdChanged()
	check(10*time.Minute, 2)
	check(18*time.Minute, 4)
	// Changes that never settle still get a push.
	for minute := 40; minute < 50; minute++ {
		now = start.Add(time.Duration(minute) * time.Minute)
		service.HouseholdChanged()
		check(time.Duration(minute)*time.Minute, 4)
	}
	now = start.Add(50 * time.Minute)
	service.HouseholdChanged()
	check(50*time.Minute, 6)
}

func TestWidgetPushesForgetDevicesAppleRejects(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	devices := &fakeWidgetDevices{devices: []Device{{ID: "phone"}}}
	sender := &fakeWidgetSender{err: &PushError{Reason: "Unregistered", InvalidDevice: true}}
	service := NewWidgetRefreshService(devices, sender, nil, func() time.Time { return now })
	service.HouseholdChanged()
	now = now.Add(2 * time.Minute)
	if err := service.Check(context.Background()); err == nil {
		t.Fatal("the rejection was hidden")
	}
	if len(devices.invalid) != 1 || devices.invalid[0].ID != "phone" {
		t.Fatalf("invalidated: %v", devices.invalid)
	}
}
