package notifications

import (
	"context"
)

// ReminderSettings keeps the household's chore reminder schedule.
type ReminderSettings interface {
	ChoreConfig
	SaveChoreSettings(ctx context.Context, enabled bool, times []string) error
}
type DeviceRegistry interface {
	Register(context.Context, Device) error
	Remove(context.Context, string, string) error
}
type ReminderManagement struct {
	settings ReminderSettings
	devices  DeviceRegistry
	hash     func(string) string
}

func NewReminderManagement(settings ReminderSettings, devices DeviceRegistry, hash func(string) string) *ReminderManagement {
	return &ReminderManagement{settings: settings, devices: devices, hash: hash}
}

func (service *ReminderManagement) Settings(ctx context.Context) (ChoreSettings, error) {
	return service.settings.ChoreSettings(ctx)
}

func (service *ReminderManagement) SaveSettings(ctx context.Context, enabled bool, times []string) error {
	return service.settings.SaveChoreSettings(ctx, enabled, times)
}

func (service *ReminderManagement) Register(ctx context.Context, device Device, bearer *string) error {
	if bearer != nil {
		hash := service.hash(*bearer)
		device.APITokenHash = &hash
	}
	return service.devices.Register(ctx, device)
}

func (service *ReminderManagement) Remove(ctx context.Context, id, user string) error {
	return service.devices.Remove(ctx, id, user)
}
