package services_test

import (
	"context"
	"testing"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
)

type choreUsersFake struct{ ids []string }

func (fake choreUsersFake) FindCandidateIDs(context.Context) ([]string, error) {
	return append([]string(nil), fake.ids...), nil
}

func TestChoreAssignmentUsesUserCapability(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := repository.NewUserRepository(database)
	user, err := users.Create(context.Background(), userapp.User{OIDCSubject: "member", Email: "member@example.com", Name: "Member", Role: userapp.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	chores := repository.NewChoreRepository(database)
	chore, err := chores.Create(context.Background(), choreapp.Chore{Name: "Wash up", CreatedByUserID: user.ID, Status: choredomain.StatusPending})
	if err != nil {
		t.Fatal(err)
	}
	service := choreapp.NewChoreService(chores, repository.NewChoreAssignmentRepository(database), choreUsersFake{ids: []string{user.ID}}, nil)
	assigned, err := service.AssignNextUser(context.Background(), chore)
	if err != nil {
		t.Fatal(err)
	}
	if assigned.AssignedToUserID == nil || *assigned.AssignedToUserID != user.ID {
		t.Fatalf("unexpected assignee: %+v", assigned.AssignedToUserID)
	}
}
