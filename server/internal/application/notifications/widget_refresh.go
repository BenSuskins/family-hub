package notifications

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// widgetSettleTime lets several quick changes share one push. It must stay
	// longer than the time a widget trusts its saved copy, which is one minute
	// in the iOS app, or the widget would ignore the push.
	widgetSettleTime = 90 * time.Second
	// widgetLongestWait sends a push even when changes keep coming.
	widgetLongestWait = 10 * time.Minute
	// widgetPushGap protects the daily allowance Apple gives each device.
	widgetPushGap = 15 * time.Minute
)

// WidgetDevices keeps the devices whose Home Screen widgets the server refreshes.
type WidgetDevices interface {
	DeviceRegistry
	DeviceInvalidator
	Devices(context.Context) ([]Device, error)
}

// WidgetSender asks a device to reload its widgets. The push carries no household data.
type WidgetSender interface {
	RefreshWidgets(context.Context, Device) error
}

// WidgetRefreshService tells devices to reload their widgets after the household's data changes.
// Pending changes live in memory. Widgets also refresh by themselves, so a restart only delays one.
type WidgetRefreshService struct {
	devices WidgetDevices
	sender  WidgetSender
	hash    func(string) string
	now     func() time.Time

	mutex       sync.Mutex
	firstChange time.Time
	lastChange  time.Time
	lastPush    time.Time
}

func NewWidgetRefreshService(
	devices WidgetDevices,
	sender WidgetSender,
	hash func(string) string,
	now func() time.Time,
) *WidgetRefreshService {
	return &WidgetRefreshService{devices: devices, sender: sender, hash: hash, now: now}
}

func (w *WidgetRefreshService) Register(ctx context.Context, device Device, bearer string) error {
	hash := w.hash(bearer)
	device.APITokenHash = &hash
	return w.devices.Register(ctx, device)
}

func (w *WidgetRefreshService) Remove(ctx context.Context, id, user string) error {
	return w.devices.Remove(ctx, id, user)
}

// HouseholdChanged records that widgets may now be out of date.
func (w *WidgetRefreshService) HouseholdChanged() {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.lastChange = w.now()
	if w.firstChange.IsZero() {
		w.firstChange = w.lastChange
	}
}

// Check sends one push to each device once the latest changes have settled.
func (w *WidgetRefreshService) Check(ctx context.Context) error {
	if w.sender == nil || !w.takeChanges(w.now()) {
		return nil
	}
	devices, err := w.devices.Devices(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, device := range devices {
		sendError := w.sender.RefreshWidgets(ctx, device)
		if sendError == nil {
			continue
		}
		// A lost push is not sent again, because the widget's own refresh covers it.
		failures = append(failures, fmt.Errorf("refreshing widgets: %w", sendError))
		if _, invalid := pushOutcome(sendError); invalid {
			failures = append(failures, w.devices.Invalidate(ctx, device))
		}
	}
	return errors.Join(failures...)
}

// takeChanges reports whether a push is due, and if so marks the changes as sent.
func (w *WidgetRefreshService) takeChanges(now time.Time) bool {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	if w.firstChange.IsZero() || now.Sub(w.lastPush) < widgetPushGap {
		return false
	}
	if now.Sub(w.lastChange) < widgetSettleTime && now.Sub(w.firstChange) < widgetLongestWait {
		return false
	}
	w.firstChange = time.Time{}
	w.lastPush = now
	return true
}
