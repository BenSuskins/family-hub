package notifications

import (
	"context"
	"errors"
	"time"
)

type reminderSlot struct {
	index      int
	now, local time.Time
}

// deliverToDevices claims, sends and finishes one reminder for each device.
// Failed sends are collected so the other devices still get theirs, while a
// failure to record the delivery stops the run.
func deliverToDevices(
	ctx context.Context,
	store ReminderDevices,
	devices []Device,
	slot reminderSlot,
	send func(Device, string) error,
) error {
	var failures []error
	for _, device := range devices {
		identifier, err := store.Claim(ctx, device.ID, slot.local.Format("2006-01-02"), slot.index, slot.now)
		if err != nil {
			return err
		}
		if identifier == "" {
			continue
		}
		sendError := send(device, identifier)
		retry, invalidDevice := pushOutcome(sendError)
		if invalidDevice {
			failures = append(failures, store.Invalidate(ctx, device))
		}
		failures = append(failures, sendError)
		if err := store.Finish(ctx, identifier, retry); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
