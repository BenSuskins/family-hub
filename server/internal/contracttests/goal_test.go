package contracttests

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/goals"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	domain "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
)

type goalFixture struct {
	service   *app.Service
	now       time.Time
	ben, alex string
	devices   *repository.SQLiteNotificationRepository
	notices   *repository.SQLiteGoalAssignmentRepository
}

func newGoalFixture(t *testing.T) *goalFixture {
	t.Helper()
	database := testutil.NewTestDatabase(t)
	fixture := &goalFixture{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), devices: repository.NewNotificationRepository(database), notices: repository.NewGoalAssignmentRepository(database)}
	for name, id := range map[string]*string{"ben": &fixture.ben, "alex": &fixture.alex} {
		user, err := repository.NewUserRepository(database).Create(context.Background(), userapp.User{OIDCSubject: name, Email: name + "@example.com", Name: name, Role: userapp.RoleMember})
		if err != nil {
			t.Fatal(err)
		}
		*id = user.ID
	}
	next := 0
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	fixture.service = app.New(repository.NewGoalRepository(database), func(context.Context) (*time.Location, error) { return location, nil }, func() string { next++; return fmt.Sprint("id", next) }, func() time.Time { return fixture.now })
	return fixture
}

func (fixture *goalFixture) create(t *testing.T, change func(*app.Draft)) []domain.Goal {
	t.Helper()
	draft := app.Draft{Sharing: app.Together, Goal: domain.Goal{Title: "Run", Cadence: domain.Weekly, Measure: domain.Count, Repeating: true, Target: 3, AssigneeIDs: []string{fixture.ben, fixture.alex}}}
	if change != nil {
		change(&draft)
	}
	goals, _, err := fixture.service.Create(context.Background(), draft, fixture.ben)
	if err != nil {
		t.Fatal(err)
	}
	return goals
}

func (fixture *goalFixture) log(goal domain.Goal, period int, id, user string, amount float64) (domain.Goal, error) {
	result, _, err := fixture.service.Log(context.Background(), goal.ID, app.Progress{EntryID: id, PeriodID: goal.Periods[period].ID, UserID: user, Amount: amount})
	return result, err
}

func TestGoalSharedProgressRetryAndUndo(t *testing.T) {
	fixture := newGoalFixture(t)
	goal := fixture.create(t, nil)[0]
	if _, err := fixture.log(goal, 0, "one", fixture.ben, 2); err != nil {
		t.Fatal(err)
	}
	goal, err := fixture.log(goal, 0, "one", fixture.ben, 2)
	if err != nil || goal.Periods[0].Progress != 2 {
		t.Fatalf("retry: %+v %v", goal.Periods, err)
	}
	if _, err := fixture.log(goal, 0, "one", fixture.alex, 2); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("reused identifier: %v", err)
	}
	goal, err = fixture.log(goal, 0, "two", fixture.alex, 1)
	if err != nil || goal.Periods[0].State != domain.Completed || len(goal.Periods[0].Entries) != 2 {
		t.Fatalf("complete: %+v %v", goal.Periods, err)
	}
	goal, _, err = fixture.service.Undo(context.Background(), goal.ID, "two", fixture.ben)
	if err != nil || goal.Periods[0].State != domain.Active || goal.Periods[0].Progress != 2 {
		t.Fatalf("undo: %+v %v", goal.Periods, err)
	}
}

func TestGoalEachCreatesSeparateGoals(t *testing.T) {
	fixture := newGoalFixture(t)
	goals := fixture.create(t, func(draft *app.Draft) {
		draft.Sharing = app.Each
		draft.Goal.Measure = domain.Milestones
		draft.Goal.Milestones = []domain.Milestone{{Title: "First"}, {Title: "Second"}}
	})
	if len(goals) != 2 || goals[0].Milestones[0].ID == goals[1].Milestones[0].ID {
		t.Fatalf("got %+v", goals)
	}
	if _, _, err := fixture.service.Log(context.Background(), goals[0].ID, app.Progress{EntryID: "x", PeriodID: goals[0].Periods[0].ID, UserID: fixture.alex, MilestoneID: goals[0].Milestones[0].ID}); !errors.Is(err, domain.ErrNotAssignee) {
		t.Fatalf("non-assignee: %v", err)
	}
}

func TestGoalCreationRollsBackForAnUnknownPerson(t *testing.T) {
	fixture := newGoalFixture(t)
	_, _, err := fixture.service.Create(context.Background(), app.Draft{Sharing: app.Each, Goal: domain.Goal{Title: "Run", Cadence: domain.Weekly, Measure: domain.Done, AssigneeIDs: []string{fixture.ben, "missing"}}}, fixture.ben)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("got %v", err)
	}
	if goals, _, err := fixture.service.List(context.Background(), true); err != nil || len(goals) != 0 {
		t.Fatalf("left %+v %v", goals, err)
	}
}

func TestGoalLateProgressCountsForThePeriodThatEnded(t *testing.T) {
	fixture := newGoalFixture(t)
	goal := fixture.create(t, nil)[0]
	fixture.now = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	goal, err := fixture.log(goal, 0, "late", fixture.ben, 3)
	if err != nil || len(goal.Periods) != 2 || goal.Periods[0].State != domain.Completed || goal.Periods[1].Progress != 0 {
		t.Fatalf("late: %+v %v", goal.Periods, err)
	}
	fixture.now = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	if _, err := fixture.log(goal, 0, "too-late", fixture.ben, 1); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("after grace: %v", err)
	}
	if _, _, err := fixture.service.Undo(context.Background(), goal.ID, "late", fixture.ben); err == nil {
		t.Fatal("undo after the grace period succeeded")
	}
	if streak, _ := goal.Streak(); streak != 1 {
		t.Fatalf("streak %d", streak)
	}
}

func TestGoalRolloverAfterDowntimeIsRepeatable(t *testing.T) {
	fixture := newGoalFixture(t)
	goal := fixture.create(t, nil)[0]
	fixture.now = time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC)
	var group sync.WaitGroup
	for range 4 {
		group.Add(1)
		go func() {
			defer group.Done()
			if err := fixture.service.Rollover(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	goal, _, err := fixture.service.Get(context.Background(), goal.ID)
	if err != nil || len(goal.Periods) != 5 || goal.Periods[3].State != domain.Missed || goal.Periods[4].State != domain.Active {
		t.Fatalf("got %+v %v", goal.Periods, err)
	}
}

func TestGoalStartingNextYearCannotBeLoggedYet(t *testing.T) {
	fixture := newGoalFixture(t)
	goal := fixture.create(t, func(draft *app.Draft) { draft.Goal.Cadence, draft.StartsNext = domain.Annual, true })[0]
	if goal.Periods[0].Start != "2027-01-01" || goal.Status(fixture.now, time.UTC) != domain.StatusUpcoming {
		t.Fatalf("got %+v", goal)
	}
	if _, err := fixture.log(goal, 0, "early", fixture.ben, 1); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("early: %v", err)
	}
	fixture.now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := fixture.log(goal, 0, "new-year", fixture.ben, 1); err != nil {
		t.Fatal(err)
	}
}

func TestGoalPauseKeepsTheStreak(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	goal := fixture.create(t, nil)[0]
	if _, err := fixture.log(goal, 0, "first", fixture.ben, 3); err != nil {
		t.Fatal(err)
	}
	fixture.now = fixture.now.AddDate(0, 0, 7)
	goal, _, err := fixture.service.SetPaused(ctx, goal.ID, true)
	if err != nil || goal.Periods[0].State != domain.Completed || goal.Periods[1].State != domain.Paused {
		t.Fatalf("pause: %+v %v", goal.Periods, err)
	}
	if _, err := fixture.log(goal, 1, "paused", fixture.ben, 1); !errors.Is(err, domain.ErrClosed) {
		t.Fatalf("logged while paused: %v", err)
	}
	fixture.now = fixture.now.AddDate(0, 0, 14)
	goal, _, err = fixture.service.SetPaused(ctx, goal.ID, false)
	if err != nil || goal.Periods[2].State != domain.Paused || goal.Periods[3].State != domain.Active {
		t.Fatalf("resume: %+v %v", goal.Periods, err)
	}
	goal, err = fixture.log(goal, 3, "back", fixture.ben, 3)
	if streak, _ := goal.Streak(); err != nil || streak != 2 {
		t.Fatalf("streak %d %v", streak, err)
	}
}

func TestGoalEditRecalculatesOnlyTheLatestPeriod(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	goal := fixture.create(t, func(draft *app.Draft) {
		draft.Goal.Measure = domain.Milestones
		draft.Goal.Milestones = []domain.Milestone{{Title: "One"}, {Title: "Two"}}
	})[0]
	first, second := goal.Milestones[0], goal.Milestones[1]
	goal, _, err := fixture.service.Log(ctx, goal.ID, app.Progress{EntryID: "tick", PeriodID: goal.Periods[0].ID, UserID: fixture.ben, MilestoneID: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.service.Log(ctx, goal.ID, app.Progress{EntryID: "again", PeriodID: goal.Periods[0].ID, UserID: fixture.alex, MilestoneID: first.ID}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second tick: %v", err)
	}
	edit := app.Edit{Title: "Redecorate", AssigneeIDs: []string{fixture.ben}, Milestones: []domain.Milestone{{ID: first.ID, Title: "Paint"}}}
	goal, _, err = fixture.service.Update(ctx, goal.ID, edit, fixture.ben)
	if err != nil || goal.Periods[0].State != domain.Completed || goal.Milestones[0] != (domain.Milestone{ID: first.ID, Title: "Paint"}) || len(goal.AssigneeIDs) != 1 {
		t.Fatalf("remove one: %+v %v", goal, err)
	}
	edit.Milestones = []domain.Milestone{{ID: second.ID, Title: "Tidy"}}
	goal, _, err = fixture.service.Update(ctx, goal.ID, edit, fixture.ben)
	if err != nil || goal.Periods[0].State != domain.Active || goal.Periods[0].Progress != 0 {
		t.Fatalf("replace: %+v %v", goal, err)
	}

	count := fixture.create(t, nil)[0]
	fixture.now = fixture.now.AddDate(0, 0, 7)
	count, _, err = fixture.service.Update(ctx, count.ID, app.Edit{Title: "Run", Target: 5, AssigneeIDs: count.AssigneeIDs}, fixture.ben)
	if err != nil || count.Periods[0].Target != 3 || count.Periods[1].Target != 5 {
		t.Fatalf("target: %+v %v", count.Periods, err)
	}
}

func TestGoalRemovingAStepKeepsLastPeriodAchievable(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	steps := func(draft *app.Draft) {
		draft.Goal.Measure = domain.Milestones
		draft.Goal.Milestones = []domain.Milestone{{Title: "One"}, {Title: "Two"}}
	}
	unfinished, finished := fixture.create(t, steps)[0], fixture.create(t, steps)[0]
	for _, milestone := range finished.Milestones {
		if _, _, err := fixture.service.Log(ctx, finished.ID, app.Progress{EntryID: milestone.ID, PeriodID: finished.Periods[0].ID, UserID: fixture.ben, MilestoneID: milestone.ID}); err != nil {
			t.Fatal(err)
		}
	}
	fixture.now = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	removeSecond := func(goal domain.Goal) domain.Goal {
		t.Helper()
		goal, _, err := fixture.service.Update(ctx, goal.ID, app.Edit{Title: "Run", AssigneeIDs: goal.AssigneeIDs, Milestones: goal.Milestones[:1]}, fixture.ben)
		if err != nil || len(goal.Periods) != 2 {
			t.Fatalf("got %+v %v", goal.Periods, err)
		}
		return goal
	}
	if goal := removeSecond(finished); goal.Periods[0].State != domain.Completed {
		t.Fatalf("finished period changed: %+v", goal.Periods[0])
	}
	unfinished = removeSecond(unfinished)
	unfinished, _, err := fixture.service.Log(ctx, unfinished.ID, app.Progress{EntryID: "late", PeriodID: unfinished.Periods[0].ID, UserID: fixture.ben, MilestoneID: unfinished.Milestones[0].ID})
	if err != nil || unfinished.Periods[0].State != domain.Completed || unfinished.Periods[1].State != domain.Active {
		t.Fatalf("late step: %+v %v", unfinished.Periods, err)
	}
}

func TestGoalArchiveKeepsHistory(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	goal := fixture.create(t, nil)[0]
	if err := fixture.service.Archive(ctx, goal.ID); err != nil {
		t.Fatal(err)
	}
	if goals, _, err := fixture.service.List(ctx, false); err != nil || len(goals) != 0 {
		t.Fatalf("active: %+v %v", goals, err)
	}
	if goals, _, err := fixture.service.List(ctx, true); err != nil || len(goals) != 1 || len(goals[0].Periods) != 1 {
		t.Fatalf("archived: %+v %v", goals, err)
	}
	if err := fixture.service.Archive(ctx, goal.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second archive: %v", err)
	}
}

func TestGoalPreferencesDefaultAndSave(t *testing.T) {
	ctx := context.Background()
	fixture := newGoalFixture(t)
	if preferences, err := fixture.service.Preferences(ctx, fixture.ben); err != nil || preferences != domain.DefaultPreferences() {
		t.Fatalf("default %+v %v", preferences, err)
	}
	want := domain.Preferences{CheckInWeekday: 6, CheckInTime: "07:30"}
	for range 2 {
		if err := fixture.service.SavePreferences(ctx, fixture.ben, want); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := fixture.service.Preferences(ctx, fixture.ben); err != nil || got != want {
		t.Fatalf("got %+v %v", got, err)
	}
	if got, err := fixture.service.Preferences(ctx, fixture.alex); err != nil || got != domain.DefaultPreferences() {
		t.Fatalf("other person %+v %v", got, err)
	}
}

func TestGoalFlowerIsKeptUntilSomeoneChangesIt(t *testing.T) {
	fixture := newGoalFixture(t)
	goal := fixture.create(t, func(draft *app.Draft) { draft.Goal.Flower = "tulip" })[0]
	flower := func(value string) *string { return &value }
	for _, test := range []struct {
		name  string
		edit  *string
		want  string
		valid bool
	}{
		{"left out", nil, "tulip", true},
		{"unknown", flower("rose"), "tulip", false},
		{"changed", flower("lupin"), "lupin", true},
		{"cleared", flower(""), "", true},
	} {
		_, _, err := fixture.service.Update(context.Background(), goal.ID, app.Edit{Title: "Run", Target: 3, AssigneeIDs: []string{fixture.ben}, Flower: test.edit}, fixture.ben)
		if test.valid && err != nil || !test.valid && !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%s: %v", test.name, err)
		}
		if saved, _, err := fixture.service.Get(context.Background(), goal.ID); err != nil || saved.Flower != test.want {
			t.Fatalf("%s: got %q, want %q (%v)", test.name, saved.Flower, test.want, err)
		}
	}
	if _, _, err := fixture.service.Create(context.Background(), app.Draft{Sharing: app.Together, Goal: domain.Goal{Title: "Run", Cadence: domain.Weekly, Measure: domain.Done, Flower: "rose", AssigneeIDs: []string{fixture.ben}}}, fixture.ben); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create with an unknown flower: %v", err)
	}
}
