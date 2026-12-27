package notifications_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
)

type broadcastFake struct {
	events     []string
	delivery   app.BroadcastDelivery
	prepareErr error
}

func (b *broadcastFake) Prepare(_ context.Context, _, _, _ string, now time.Time) (time.Time, error) {
	b.events = append(b.events, "prepare")
	return now.Add(time.Minute), b.prepareErr
}

func (b *broadcastFake) Deliveries(context.Context, string) ([]app.BroadcastDelivery, error) {
	return []app.BroadcastDelivery{b.delivery}, nil
}

func (b *broadcastFake) Claim(context.Context, string, time.Time) (bool, error) {
	b.events = append(b.events, "claim")
	return true, nil
}

func (b *broadcastFake) Finish(_ context.Context, _ string, state app.DeliveryState) error {
	b.events = append(b.events, "finish")
	b.delivery.State = state
	return nil
}

func (b *broadcastFake) Invalidate(context.Context, app.Device) error {
	b.events = append(b.events, "invalidate")
	return nil
}

type senderFake struct {
	store *broadcastFake
	err   error
}

func (s senderFake) SendMessage(_ context.Context, _ app.Device, _ app.PushMessage, _ string, _ time.Time) error {
	s.store.events = append(s.store.events, "send")
	return s.err
}

func TestBroadcastClaimsBeforeSendingAndFinishesAfter(t *testing.T) {
	store := &broadcastFake{delivery: app.BroadcastDelivery{ID: "delivery", Device: app.Device{ID: "device"}}}
	service := app.NewBroadcastService(store, store, senderFake{store: store})
	result, err := service.Send(context.Background(), "request", "user", "hello", time.Now())
	if err != nil || result.Accepted != 1 || len(store.events) != 4 || store.events[0] != "prepare" || store.events[1] != "claim" || store.events[2] != "send" || store.events[3] != "finish" {
		t.Fatalf("result=%+v events=%v err=%v", result, store.events, err)
	}
}

func TestBroadcastDoesNotSendWhenPrepareFails(t *testing.T) {
	store := &broadcastFake{prepareErr: errors.New("commit failed")}
	service := app.NewBroadcastService(store, store, senderFake{store: store})
	_, err := service.Send(context.Background(), "request", "user", "hello", time.Now())
	if err == nil || len(store.events) != 1 {
		t.Fatalf("events=%v error=%v", store.events, err)
	}
}

func TestBroadcastInvalidDeviceIsRemovedBeforeFinishing(t *testing.T) {
	store := &broadcastFake{delivery: app.BroadcastDelivery{ID: "delivery", Device: app.Device{ID: "device"}}}
	sender := senderFake{store: store, err: &app.PushError{Reason: "invalid", InvalidDevice: true}}
	result, err := app.NewBroadcastService(store, store, sender).Send(context.Background(), "request", "user", "hello", time.Now())
	if err != nil || result.Failed != 1 || store.delivery.State != app.DeliveryFailed || len(store.events) != 5 || store.events[3] != "invalidate" || store.events[4] != "finish" {
		t.Fatalf("result=%+v state=%q events=%v err=%v", result, store.delivery.State, store.events, err)
	}
}
