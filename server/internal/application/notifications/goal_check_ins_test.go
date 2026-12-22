package notifications_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type checkInsFake struct {
	schedules map[string]app.GoalCheckInSchedule
	goals     map[string][]app.CheckInGoal
	location  *time.Location
}

func (fake checkInsFake) CheckInSchedule(_ context.Context, id string) (app.GoalCheckInSchedule, error) {
	return fake.schedules[id], nil
}

func (fake checkInsFake) CheckInGoals(_ context.Context, id string) ([]app.CheckInGoal, error) {
	return fake.goals[id], nil
}

func (fake checkInsFake) HouseholdLocation(context.Context) (*time.Location, error) {
	return fake.location, nil
}

type checkInDevicesFake struct {
	devices     []app.Device
	states      map[string]string
	invalidated []string
}

func (fake *checkInDevicesFake) Devices(context.Context) ([]app.Device, error) {
	return fake.devices, nil
}

func (fake *checkInDevicesFake) Claim(_ context.Context, device, date string, slot int, _ time.Time) (string, error) {
	key := device + "|" + date
	if slot != 3 || fake.states[key] == "finished" {
		return "", nil
	}
	fake.states[key] = "sending"
	return key, nil
}

func (fake *checkInDevicesFake) Finish(_ context.Context, id string, retry bool) error {
	fake.states[id] = map[bool]string{true: "retry", false: "finished"}[retry]
	return nil
}

func (fake *checkInDevicesFake) Invalidate(_ context.Context, device app.Device) error {
	fake.invalidated = append(fake.invalidated, device.ID)
	return nil
}
func (*checkInDevicesFake) Prune(context.Context, string) error { return nil }

type checkInSenderFake struct {
	sent   []string
	bodies map[string]string
	err    error
}

func (fake *checkInSenderFake) SendMessage(_ context.Context, device app.Device, message app.PushMessage, _ string, _ time.Time) error {
	fake.sent = append(fake.sent, device.ID)
	fake.bodies[device.ID] = message.Body
	return fake.err
}

func TestGoalCheckInsReachOnlyTheRightPerson(t *testing.T) {
	location, err := time.LoadLocation("Europe/London")
	assert.NoError(t, err)
	sunday := app.GoalCheckInSchedule{Enabled: true, Weekday: 1, Time: "18:00"}
	off := sunday
	off.Enabled = false
	goals := []app.CheckInGoal{{Title: "Run", Progress: "2 of 3"}}
	fake := checkInsFake{
		location:  location,
		schedules: map[string]app.GoalCheckInSchedule{"ben": sunday, "alex": {Enabled: true, Weekday: 7, Time: "09:00"}, "off": off, "idle": sunday},
		goals:     map[string][]app.CheckInGoal{"ben": goals, "alex": {{Title: "Read", Progress: "4 of 12"}}, "off": goals},
	}
	devices := []app.Device{{ID: "ben-phone", UserID: "ben"}, {ID: "alex-phone", UserID: "alex"}, {ID: "ben-pad", UserID: "ben"}, {ID: "off-phone", UserID: "off"}, {ID: "idle-phone", UserID: "idle"}}
	tests := []struct {
		name string
		at   time.Time
		want []string
	}{
		{"before", time.Date(2026, 12, 27, 17, 59, 59, 0, location), nil},
		{"on time", time.Date(2026, 12, 27, 18, 0, 0, 0, location), []string{"ben-phone", "ben-pad"}},
		{"after the window", time.Date(2026, 12, 27, 18, 5, 0, 0, location), nil},
		{"other person", time.Date(2026, 12, 26, 9, 1, 0, 0, location), []string{"alex-phone"}},
		{"summer time", time.Date(2026, 7, 5, 17, 1, 0, 0, time.UTC), []string{"ben-phone", "ben-pad"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := &checkInDevicesFake{devices: devices, states: map[string]string{}}
			sender := &checkInSenderFake{bodies: map[string]string{}}
			service := app.NewGoalCheckInService(fake, registry, sender)
			for range 2 {
				assert.NoError(t, service.Check(context.Background(), test.at))
			}
			if !slices.Equal(sender.sent, test.want) {
				t.Fatalf("sent %v", sender.sent)
			}
			for device, body := range sender.bodies {
				if strings.HasPrefix(device, "ben") != strings.Contains(body, "Run") {
					t.Fatalf("%s received %q", device, body)
				}
			}
		})
	}
}

func TestGoalCheckInRetriesAndRemovesInvalidDevices(t *testing.T) {
	fake := checkInsFake{location: time.UTC, schedules: map[string]app.GoalCheckInSchedule{"ben": {Enabled: true, Weekday: 1, Time: "18:00"}}, goals: map[string][]app.CheckInGoal{"ben": {{Title: "Run"}}}}
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		err         error
		attempts    int
		invalidated int
	}{
		"transport": {errors.New("offline"), 2, 0},
		"retryable": {&app.PushError{Reason: "busy", Retry: true}, 2, 0},
		"invalid":   {&app.PushError{Reason: "BadDeviceToken", InvalidDevice: true}, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			registry := &checkInDevicesFake{devices: []app.Device{{ID: "phone", UserID: "ben"}}, states: map[string]string{}}
			sender := &checkInSenderFake{bodies: map[string]string{}, err: test.err}
			service := app.NewGoalCheckInService(fake, registry, sender)
			if err := service.Check(context.Background(), now); !errors.Is(err, test.err) {
				t.Fatalf("got %v", err)
			}
			if err := service.Check(context.Background(), now.Add(time.Minute)); test.attempts > 1 && !errors.Is(err, test.err) {
				t.Fatalf("retry got %v", err)
			}
			if len(sender.sent) != test.attempts || len(registry.invalidated) != test.invalidated {
				t.Fatalf("sent %v invalidated %v", sender.sent, registry.invalidated)
			}
		})
	}
}

func TestGoalCheckInMessage(t *testing.T) {
	goal := app.CheckInGoal{Title: "Run", Progress: "2 of 3"}
	done := app.CheckInGoal{Title: "Read", Complete: true}
	for _, test := range []struct {
		goals []app.CheckInGoal
		want  string
	}{
		{[]app.CheckInGoal{goal, done}, "Run: 2 of 3"},
		{[]app.CheckInGoal{goal, goal, goal, goal, goal}, "Run: 2 of 3\nRun: 2 of 3\nRun: 2 of 3\nand 2 more"},
		{[]app.CheckInGoal{done}, "You’ve hit every goal. Take a moment to enjoy it."},
	} {
		if got := app.GoalCheckInMessage(test.goals); got.Body != test.want || got.URL != "familyhub://goals/check-in" {
			t.Errorf("got %+v", got)
		}
	}
}
