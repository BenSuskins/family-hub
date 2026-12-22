package notifications_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
)

type assignmentsFake struct {
	pending     []app.GoalAssignment
	states      map[string]app.DeliveryState
	invalidated []string
}

func (fake *assignmentsFake) Pending(context.Context, time.Time) ([]app.GoalAssignment, error) {
	return fake.pending, nil
}

func (fake *assignmentsFake) Claim(_ context.Context, id string, _ time.Time) (bool, error) {
	state := fake.states[id]
	if state != "" && state != app.DeliveryRetry {
		return false, nil
	}
	fake.states[id] = app.DeliverySending
	return true, nil
}

func (fake *assignmentsFake) Finish(_ context.Context, id string, state app.DeliveryState) error {
	fake.states[id] = state
	return nil
}
func (*assignmentsFake) Prune(context.Context, time.Time) error { return nil }
func (fake *assignmentsFake) Invalidate(_ context.Context, device app.Device) error {
	fake.invalidated = append(fake.invalidated, device.ID)
	return nil
}

func TestGoalAssignmentDelivery(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		state       app.DeliveryState
		sends       int
		invalidated []string
	}{
		{"accepted", nil, app.DeliveryAccepted, 1, nil},
		{"network failure", errors.New("offline"), app.DeliveryRetry, 2, nil},
		{"rejected", &app.PushError{Reason: "bad"}, app.DeliveryFailed, 1, nil},
		{"device removed", &app.PushError{Reason: "gone", InvalidDevice: true}, app.DeliveryFailed, 1, []string{"phone"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &assignmentsFake{pending: []app.GoalAssignment{{DeliveryID: "one", GoalID: "g", Title: "Run", Device: app.Device{ID: "phone"}}}, states: map[string]app.DeliveryState{}}
			sender := &checkInSenderFake{bodies: map[string]string{}, err: test.err}
			service := app.NewGoalAssignmentService(store, store, sender)
			for range 2 {
				if err := service.Check(context.Background(), time.Now()); test.err == nil && err != nil {
					t.Fatal(err)
				}
			}
			if store.states["one"] != test.state || len(sender.sent) != test.sends || !slices.Equal(store.invalidated, test.invalidated) {
				t.Fatalf("state %q, sent %v, invalidated %v", store.states["one"], sender.sent, store.invalidated)
			}
		})
	}
}

func TestGoalAssignmentMessage(t *testing.T) {
	got := app.GoalAssignmentMessage(app.GoalAssignment{GoalID: "abc", Title: "Go for\na run", Target: "3 runs every week", AssignedBy: "Alex"})
	want := app.PushMessage{Title: "New goal from Alex", Body: "Go for a run: 3 runs every week", URL: "familyhub://goals/abc", ThreadID: "goal-assignments"}
	if got != want {
		t.Fatalf("got %+v", got)
	}
	if got := app.GoalAssignmentMessage(app.GoalAssignment{Title: "Book the MOT"}); got.Title != "New goal" || got.Body != "Book the MOT" {
		t.Fatalf("got %+v", got)
	}
}
