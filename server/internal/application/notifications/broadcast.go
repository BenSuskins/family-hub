package notifications

import (
	"context"
	"errors"
	"time"
)

type PushMessage struct {
	Title    string
	Body     string
	URL      string
	ThreadID string
}

type MessageSender interface {
	SendMessage(context.Context, Device, PushMessage, string, time.Time) error
}

type PushError struct {
	Reason        string
	InvalidDevice bool
	Retry         bool
}

func (failure *PushError) Error() string { return "push rejected: " + failure.Reason }

// pushOutcome says whether a failed send is worth retrying and whether the
// device should be dropped. Failures that Apple did not explain are retried.
func pushOutcome(err error) (retry, invalidDevice bool) {
	if err == nil {
		return false, false
	}
	var failure *PushError
	if errors.As(err, &failure) {
		return failure.Retry, failure.InvalidDevice
	}
	return true, false
}

type DeliveryState string

const (
	DeliveryPending  DeliveryState = "pending"
	DeliverySending  DeliveryState = "sending"
	DeliveryAccepted DeliveryState = "accepted"
	DeliveryRetry    DeliveryState = "retry"
	DeliveryFailed   DeliveryState = "failed"
)

func deliveryState(err error, retry bool) DeliveryState {
	switch {
	case err == nil:
		return DeliveryAccepted
	case retry:
		return DeliveryRetry
	default:
		return DeliveryFailed
	}
}

type BroadcastDelivery struct {
	ID     string
	Device Device
	State  DeliveryState
}
type BroadcastStore interface {
	Prepare(context.Context, string, string, string, time.Time) (time.Time, error)
	Deliveries(context.Context, string) ([]BroadcastDelivery, error)
	Claim(context.Context, string, time.Time) (bool, error)
	Finish(context.Context, string, DeliveryState) error
}
type DeviceInvalidator interface {
	Invalidate(context.Context, Device) error
}

type BroadcastService struct {
	broadcasts BroadcastStore
	devices    DeviceInvalidator
	sender     MessageSender
}

func NewBroadcastService(broadcasts BroadcastStore, devices DeviceInvalidator, sender MessageSender) *BroadcastService {
	return &BroadcastService{broadcasts: broadcasts, devices: devices, sender: sender}
}

func (service *BroadcastService) Send(ctx context.Context, identifier, userID, message string, now time.Time) (BroadcastResult, error) {
	expires, err := service.broadcasts.Prepare(ctx, identifier, userID, message, now)
	if err != nil {
		return BroadcastResult{}, err
	}
	deliveries, err := service.broadcasts.Deliveries(ctx, identifier)
	if err != nil {
		return BroadcastResult{}, err
	}
	for _, delivery := range deliveries {
		if !now.Before(expires) || delivery.Device.ID == "" {
			continue
		}
		if err := service.deliver(ctx, delivery, message, now, expires); err != nil {
			return BroadcastResult{}, err
		}
	}
	deliveries, err = service.broadcasts.Deliveries(ctx, identifier)
	if err != nil {
		return BroadcastResult{}, err
	}
	return countDeliveries(deliveries), nil
}

func (service *BroadcastService) deliver(ctx context.Context, delivery BroadcastDelivery, message string, now, expires time.Time) error {
	claimed, err := service.broadcasts.Claim(ctx, delivery.ID, now)
	if err != nil || !claimed {
		return err
	}
	push := PushMessage{Title: "Family message", Body: message, URL: "familyhub://today", ThreadID: "family-broadcasts"}
	sendError := service.sender.SendMessage(ctx, delivery.Device, push, delivery.ID, expires)
	retry, invalidDevice := pushOutcome(sendError)
	if invalidDevice {
		if err := service.devices.Invalidate(ctx, delivery.Device); err != nil {
			return err
		}
	}
	return service.broadcasts.Finish(ctx, delivery.ID, deliveryState(sendError, retry))
}

func countDeliveries(deliveries []BroadcastDelivery) BroadcastResult {
	result := BroadcastResult{}
	for _, delivery := range deliveries {
		if delivery.State == DeliveryAccepted {
			result.Accepted++
		} else {
			result.Failed++
		}
	}
	return result
}
