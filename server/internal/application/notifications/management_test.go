package notifications_test

import (
	"context"
	"testing"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
)

type managementStoreFake struct{ device app.Device }

func (m *managementStoreFake) Register(_ context.Context, device app.Device) error {
	m.device = device
	return nil
}
func (m *managementStoreFake) Remove(context.Context, string, string) error { return nil }

type reminderSettingsFake struct{ reminderConfigFake }

func (reminderSettingsFake) SaveChoreSettings(context.Context, bool, []string) error { return nil }

func TestRegisterDeviceStoresHashedCredential(t *testing.T) {
	store := &managementStoreFake{}
	service := app.NewReminderManagement(reminderSettingsFake{}, store, func(string) string { return "hashed" })
	token := "token"
	if err := service.Register(context.Background(), app.Device{ID: "device", UserID: "user"}, &token); err != nil {
		t.Fatal(err)
	}
	if store.device.APITokenHash == nil || *store.device.APITokenHash != "hashed" {
		t.Fatalf("device=%+v", store.device)
	}
}
