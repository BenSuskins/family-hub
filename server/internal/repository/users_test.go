package repository_test

import (
	"context"
	"testing"

	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestUserRepository_CreateAndFindByID(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	user := userapp.User{
		OIDCSubject: "sub-123",
		Email:       "test@example.com",
		Name:        "Test User",
		AvatarURL:   "https://example.com/avatar.png",
		Role:        userapp.RoleAdmin,
	}

	created, err := repo.Create(ctx, user)
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	found, err := repo.Find(ctx, created.ID)
	if err != nil {
		t.Fatalf("finding user: %v", err)
	}
	if found.Name != "Test User" {
		t.Errorf("expected name 'Test User', got '%s'", found.Name)
	}
	if found.Role != userapp.RoleAdmin {
		t.Errorf("expected role admin, got '%s'", found.Role)
	}
	if found.AvatarURL != "https://example.com/avatar.png" {
		t.Errorf("expected avatar URL 'https://example.com/avatar.png', got '%s'", found.AvatarURL)
	}
}

func TestUserRepository_FindByOIDCSubject(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	user := userapp.User{
		OIDCSubject: "unique-subject",
		Email:       "test@example.com",
		Name:        "Test User",
		Role:        userapp.RoleMember,
	}
	assert.Must(repo.Create(ctx, user))(t)

	found, err := repo.FindByOIDCSubject(ctx, "unique-subject")
	if err != nil {
		t.Fatalf("finding user by subject: %v", err)
	}
	if found.Email != "test@example.com" {
		t.Errorf("expected email 'test@example.com', got '%s'", found.Email)
	}
}

func TestUserRepository_Count(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	count, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("counting users: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 users, got %d", count)
	}

	assert.Must(repo.Create(ctx, userapp.User{OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleAdmin}))(t)

	count, err = repo.Count(ctx)
	if err != nil {
		t.Fatalf("counting users: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 user, got %d", count)
	}
}

func TestUserRepository_AvatarData(t *testing.T) {
	repo := repository.NewUserRepository(testutil.NewTestDatabase(t))
	ctx := context.Background()
	user := createTestUser(t, repo)
	checkAvatar := func(want string) {
		t.Helper()
		if data, err := repo.FindAvatarData(ctx, user.ID); err != nil || data != want {
			t.Fatalf("avatar = %q, %v, want %q", data, err, want)
		}
	}

	checkAvatar("")
	assert.NoError(t, repo.SetAvatar(ctx, user.ID, "data:image/png;base64,iVBORw0KGgo="))
	checkAvatar("data:image/png;base64,iVBORw0KGgo=")
	assert.NoError(t, repo.ClearAvatar(ctx, user.ID))
	checkAvatar("")
}
