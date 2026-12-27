package notifications_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/adapters/storedsettings"
	"github.com/bensuskins/family-hub/internal/application/bins"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestBinReminderMessageGroupsCollectionNames(t *testing.T) {
	collections := []notifications.BinCollection{
		{Name: "Food caddy"},
		{Name: "Garden bin"},
	}
	date := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	message := notifications.BinReminderMessage(collections, date)
	if message.Title != "Bins out tonight" || message.Body != "Food caddy and garden bin are due tomorrow, Wed 28 Oct." {
		t.Fatalf("unexpected reminder: %+v", message)
	}
	if strings.Contains(message.Body, "7am") || strings.Contains(message.Body, "7.00AM") {
		t.Fatalf("reminder includes a collection-time instruction: %q", message.Body)
	}
}

type fakeBinMessageSender struct {
	messages []notifications.PushMessage
}

func (sender *fakeBinMessageSender) SendMessage(_ context.Context, _ notifications.Device, message notifications.PushMessage, _ string, _ time.Time) error {
	sender.messages = append(sender.messages, message)
	return nil
}

func TestBinReminderSendsOnceAtSevenToRegisteredDevices(t *testing.T) {
	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(ctx, userapp.User{OIDCSubject: "bin-reminders", Email: "bins@example.com", Name: "Family", Role: userapp.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	settings := sqlite.NewSettingsRepository(database)
	if err := storedsettings.NewBinScheduleAdapter(settings).Save(ctx, bins.Schedule{Collections: []bins.Collection{
		{Date: "2026-10-28", Type: "food_caddy", Name: "Food caddy"},
		{Date: "2026-10-28", Type: "garden", Name: "Garden bin"},
	}, Enabled: true, UploadedAt: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	devices := sqlite.NewNotificationRepository(database)
	if err := devices.Register(ctx, notifications.Device{ID: "phone", UserID: user.ID, Token: "device-token", Environment: "sandbox"}); err != nil {
		t.Fatal(err)
	}
	sender := &fakeBinMessageSender{}
	service := notifications.NewBinReminderService(storedsettings.NewReminderConfig(settings), devices, sender)
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 27, 19, 0, 0, 0, location)
	for range 2 {
		if err := service.Check(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(sender.messages) != 1 {
		t.Fatalf("sent %d messages, want one", len(sender.messages))
	}
	if sender.messages[0].Body != "Food caddy and garden bin are due tomorrow, Wed 28 Oct." {
		t.Fatalf("unexpected reminder body: %q", sender.messages[0].Body)
	}
}
