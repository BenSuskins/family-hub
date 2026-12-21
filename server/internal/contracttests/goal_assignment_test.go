package contracttests

import (
	"context"
	"slices"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/goals"
	"github.com/bensuskins/family-hub/internal/application/notifications"
	domain "github.com/bensuskins/family-hub/internal/domain/goals"
)

func (fixture *goalFixture) addDevices(t *testing.T) {
	t.Helper()
	for id, user := range map[string]string{"ben-phone": fixture.ben, "alex-phone": fixture.alex, "alex-pad": fixture.alex} {
		if err := fixture.devices.Register(context.Background(), notifications.Device{ID: id, UserID: user, Token: id, Environment: "production"}); err != nil {
			t.Fatal(err)
		}
	}
}

func (fixture *goalFixture) pending(t *testing.T) []notifications.GoalAssignment {
	t.Helper()
	pending, err := fixture.notices.Pending(context.Background(), fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func (fixture *goalFixture) pendingDevices(t *testing.T) []string {
	t.Helper()
	devices := []string{}
	for _, item := range fixture.pending(t) {
		devices = append(devices, item.Device.ID)
	}
	slices.Sort(devices)
	return devices
}

var alexDevices = []string{"alex-pad", "alex-phone"}

func TestGoalAssignmentQueuesOnlyForOtherPeople(t *testing.T) {
	for _, sharing := range []app.Sharing{app.Together, app.Each} {
		t.Run(string(sharing), func(t *testing.T) {
			fixture := newGoalFixture(t)
			fixture.addDevices(t)
			goals := fixture.create(t, func(draft *app.Draft) { draft.Sharing, draft.Goal.Unit = sharing, "runs" })
			if got := fixture.pendingDevices(t); !slices.Equal(got, alexDevices) {
				t.Fatalf("queued for %v", got)
			}
			got := fixture.pending(t)[0]
			if got.Title != "Run" || got.AssignedBy != "ben" || got.Target != "3 runs every week" || got.GoalID != goals[len(goals)-1].ID || !got.Expires.Equal(fixture.now.Add(24*time.Hour)) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestGoalAssignmentEditsNotifyNewPeopleOnce(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	fixture.addDevices(t)
	goal := fixture.create(t, func(draft *app.Draft) { draft.Goal.AssigneeIDs = []string{fixture.ben} })[0]
	if got := fixture.pendingDevices(t); len(got) != 0 {
		t.Fatalf("own goal queued for %v", got)
	}
	edit := func(people ...string) {
		t.Helper()
		if _, _, err := fixture.service.Update(ctx, goal.ID, app.Edit{Title: "Run", Target: 3, AssigneeIDs: people}, fixture.ben); err != nil {
			t.Fatal(err)
		}
	}
	edit(fixture.ben, fixture.alex)
	for _, item := range fixture.pending(t) {
		if claimed, err := fixture.notices.Claim(ctx, item.DeliveryID, fixture.now); err != nil || !claimed {
			t.Fatalf("claim %v %v", claimed, err)
		}
		if claimed, err := fixture.notices.Claim(ctx, item.DeliveryID, fixture.now); err != nil || claimed {
			t.Fatalf("second claim %v %v", claimed, err)
		}
		if err := fixture.notices.Finish(ctx, item.DeliveryID, notifications.DeliveryAccepted); err != nil {
			t.Fatal(err)
		}
	}
	edit(fixture.ben, fixture.alex)
	if got := fixture.pendingDevices(t); len(got) != 0 {
		t.Fatalf("unchanged people queued again: %v", got)
	}
	edit(fixture.ben)
	edit(fixture.ben, fixture.alex)
	if got := fixture.pendingDevices(t); !slices.Equal(got, alexDevices) {
		t.Fatalf("assigned again: %v", got)
	}
}

func TestGoalAssignmentIsDroppedWhenItNoLongerApplies(t *testing.T) {
	ctx := context.Background()
	tests := map[string]func(*goalFixture, domain.Goal) error{
		"deleted": func(fixture *goalFixture, goal domain.Goal) error { return fixture.service.Archive(ctx, goal.ID) },
		"person removed": func(fixture *goalFixture, goal domain.Goal) error {
			_, _, err := fixture.service.Update(ctx, goal.ID, app.Edit{Title: "Run", Target: 3, AssigneeIDs: []string{fixture.ben}}, fixture.ben)
			return err
		},
		"opted out": func(fixture *goalFixture, _ domain.Goal) error {
			preferences := domain.DefaultPreferences()
			preferences.NotifyWhenAssigned = false
			return fixture.service.SavePreferences(ctx, fixture.alex, preferences)
		},
		"expired": func(fixture *goalFixture, _ domain.Goal) error {
			fixture.now = fixture.now.Add(24 * time.Hour)
			return fixture.notices.Prune(ctx, fixture.now)
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			fixture := newGoalFixture(t)
			fixture.addDevices(t)
			goal := fixture.create(t, nil)[0]
			if len(fixture.pending(t)) != 2 {
				t.Fatal("nothing was queued")
			}
			if err := change(fixture, goal); err != nil {
				t.Fatal(err)
			}
			if got := fixture.pendingDevices(t); len(got) != 0 {
				t.Fatalf("still queued for %v", got)
			}
		})
	}
}

func TestGoalAssignmentRollsBackWithTheGoal(t *testing.T) {
	fixture := newGoalFixture(t)
	fixture.addDevices(t)
	_, _, err := fixture.service.Create(context.Background(), app.Draft{Sharing: app.Each, Goal: domain.Goal{Title: "Run", Cadence: domain.Weekly, Measure: domain.Done, AssigneeIDs: []string{fixture.alex, "missing"}}}, fixture.ben)
	if err == nil {
		t.Fatal("unknown person accepted")
	}
	if got := fixture.pendingDevices(t); len(got) != 0 {
		t.Fatalf("queued for %v", got)
	}
}
