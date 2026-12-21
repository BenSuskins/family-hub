package notifications

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type GoalAssignment struct {
	DeliveryID, GoalID, Title string
	// Target describes what the goal asks for. It can be empty.
	Target string
	// AssignedBy is empty when that person no longer has an account.
	AssignedBy string
	Device     Device
	Expires    time.Time
}

type GoalAssignmentStore interface {
	// Pending returns unsent notifications for goals the person still has.
	Pending(context.Context, time.Time) ([]GoalAssignment, error)
	Claim(context.Context, string, time.Time) (bool, error)
	Finish(context.Context, string, DeliveryState) error
	// Prune removes notifications that expired before the given time.
	Prune(context.Context, time.Time) error
}

// GoalAssignmentService tells people about goals someone else gave them.
type GoalAssignmentService struct {
	assignments GoalAssignmentStore
	devices     DeviceInvalidator
	sender      MessageSender
}

func NewGoalAssignmentService(assignments GoalAssignmentStore, devices DeviceInvalidator, sender MessageSender) *GoalAssignmentService {
	return &GoalAssignmentService{assignments: assignments, devices: devices, sender: sender}
}

func (service *GoalAssignmentService) Check(ctx context.Context, now time.Time) error {
	if err := service.assignments.Prune(ctx, now); err != nil {
		return err
	}
	if service.sender == nil {
		return nil
	}
	pending, err := service.assignments.Pending(ctx, now)
	if err != nil {
		return err
	}
	var failures []error
	for _, assignment := range pending {
		if err := service.deliver(ctx, assignment, now); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (service *GoalAssignmentService) deliver(ctx context.Context, assignment GoalAssignment, now time.Time) error {
	claimed, err := service.assignments.Claim(ctx, assignment.DeliveryID, now)
	if err != nil || !claimed {
		return err
	}
	state := DeliveryAccepted
	var failure error
	if err := service.sender.SendMessage(ctx, assignment.Device, GoalAssignmentMessage(assignment), assignment.DeliveryID, assignment.Expires); err != nil {
		failure = fmt.Errorf("goal assignment delivery %s: %w", assignment.DeliveryID, err)
		state = DeliveryRetry
		var pushError *PushError
		if errors.As(err, &pushError) {
			if !pushError.Retry {
				state = DeliveryFailed
			}
			if pushError.InvalidDevice {
				failure = errors.Join(failure, service.devices.Invalidate(ctx, assignment.Device))
			}
		}
	}
	return errors.Join(failure, service.assignments.Finish(ctx, assignment.DeliveryID, state))
}

func GoalAssignmentMessage(assignment GoalAssignment) PushMessage {
	message := PushMessage{Title: "New goal", Body: strings.Join(strings.Fields(assignment.Title), " "), URL: "familyhub://goals/" + assignment.GoalID, ThreadID: "goal-assignments"}
	if assignment.AssignedBy != "" {
		message.Title += " from " + assignment.AssignedBy
	}
	if assignment.Target != "" {
		message.Body += ": " + assignment.Target
	}
	return message
}
