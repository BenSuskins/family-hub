package chores_test

import (
	"context"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/google/uuid"
)

type choreUsersFake struct{ ids []string }

func (fake choreUsersFake) FindCandidateIDs(context.Context) ([]string, error) {
	return append([]string(nil), fake.ids...), nil
}

func TestChoreAssignmentUsesUserCapability(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(context.Background(), userapp.User{OIDCSubject: "member", Email: "member@example.com", Name: "Member", Role: userapp.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	chores := sqlite.NewChoreRepository(database)
	chore, err := chores.Create(context.Background(), choreapp.Chore{Name: "Wash up", CreatedByUserID: user.ID, Status: choredomain.StatusPending})
	if err != nil {
		t.Fatal(err)
	}
	service := choreapp.NewChoreService(choreapp.Dependencies{
		Chores: chores, Assignments: sqlite.NewChoreAssignmentRepository(database), Users: choreUsersFake{ids: []string{user.ID}},
		ParseRecurrence: recurrence.Parse, NewID: uuid.NewString, Now: time.Now, Timezone: testutil.HouseholdTimezone,
	})
	assigned, err := service.AssignNextUser(context.Background(), chore)
	if err != nil {
		t.Fatal(err)
	}
	if assigned.AssignedToUserID == nil || *assigned.AssignedToUserID != user.ID {
		t.Fatalf("unexpected assignee: %+v", assigned.AssignedToUserID)
	}
}
