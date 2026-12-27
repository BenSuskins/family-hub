package repository_test

import (
	"context"
	"testing"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestChoreRepository_SetAndGetEligibleAssignees(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	user2 := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-2",
		Email:       "user2@test.com",
		Name:        "User Two",
		Role:        userapp.RoleMember,
	}))(t)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Test Chore",
		CreatedByUserID: user.ID,
	}))(t)

	err := choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{user.ID, user2.ID})
	if err != nil {
		t.Fatalf("setting eligible assignees: %v", err)
	}

	assignees, err := choreRepo.GetEligibleAssignees(ctx, chore.ID)
	if err != nil {
		t.Fatalf("getting eligible assignees: %v", err)
	}

	if len(assignees) != 2 {
		t.Fatalf("expected 2 eligible assignees, got %d", len(assignees))
	}
}

func TestChoreRepository_SetEligibleAssignees_ReplaceExisting(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	user2 := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-2",
		Email:       "user2@test.com",
		Name:        "User Two",
		Role:        userapp.RoleMember,
	}))(t)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Test Chore",
		CreatedByUserID: user.ID,
	}))(t)

	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{user.ID, user2.ID}))
	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{user2.ID}))

	assignees, err := choreRepo.GetEligibleAssignees(ctx, chore.ID)
	if err != nil {
		t.Fatalf("getting eligible assignees: %v", err)
	}

	if len(assignees) != 1 {
		t.Fatalf("expected 1 eligible assignee after replacement, got %d", len(assignees))
	}
	if assignees[0] != user2.ID {
		t.Errorf("expected user2 ID, got %s", assignees[0])
	}
}

func TestChoreRepository_GetEligibleAssignees_Empty(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Test Chore",
		CreatedByUserID: user.ID,
	}))(t)

	assignees, err := choreRepo.GetEligibleAssignees(ctx, chore.ID)
	if err != nil {
		t.Fatalf("getting eligible assignees: %v", err)
	}
	if len(assignees) != 0 {
		t.Fatalf("expected 0 eligible assignees, got %d", len(assignees))
	}
}

func TestChoreRepository_SetEligibleAssignees_ClearAll(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Test Chore",
		CreatedByUserID: user.ID,
	}))(t)

	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{user.ID}))
	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, nil))

	assignees, err := choreRepo.GetEligibleAssignees(ctx, chore.ID)
	if err != nil {
		t.Fatalf("getting eligible assignees: %v", err)
	}
	if len(assignees) != 0 {
		t.Fatalf("expected 0 eligible assignees after clearing, got %d", len(assignees))
	}
}
