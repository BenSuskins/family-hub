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

func TestUserRepository_FindAll(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	assert.Must(repo.Create(ctx, userapp.User{OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleAdmin}))(t)
	assert.Must(repo.Create(ctx, userapp.User{OIDCSubject: "s2", Email: "b@test.com", Name: "Bob", Role: userapp.RoleMember}))(t)

	users, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("finding users: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
}

func TestUserRepository_UpdateRole(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	created := assert.Must(repo.Create(ctx, userapp.User{
		OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleMember,
	}))(t)

	if err := repo.SetRole(ctx, created.ID, userapp.RoleAdmin); err != nil {
		t.Fatalf("updating role: %v", err)
	}

	found := assert.Must(repo.Find(ctx, created.ID))(t)
	if found.Role != userapp.RoleAdmin {
		t.Errorf("expected admin role, got '%s'", found.Role)
	}
}

func TestUserRepository_UpdateProfile(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	created := assert.Must(repo.Create(ctx, userapp.User{
		OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleMember,
	}))(t)

	if err := repo.UpdateProfile(ctx, created.ID, "Alice Updated", "new@test.com", "https://example.com/new.png"); err != nil {
		t.Fatalf("updating profile: %v", err)
	}

	found := assert.Must(repo.Find(ctx, created.ID))(t)
	if found.Name != "Alice Updated" {
		t.Errorf("expected name 'Alice Updated', got '%s'", found.Name)
	}
	if found.Email != "new@test.com" {
		t.Errorf("expected email 'new@test.com', got '%s'", found.Email)
	}
	if found.AvatarURL != "https://example.com/new.png" {
		t.Errorf("expected avatar URL 'https://example.com/new.png', got '%s'", found.AvatarURL)
	}
}

func TestUserRepository_UpdateAvatar(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	created := assert.Must(repo.Create(ctx, userapp.User{
		OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleMember,
	}))(t)

	dataURI := "data:image/png;base64,iVBORw0KGgo="

	if err := repo.SetAvatar(ctx, created.ID, dataURI); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}

	avatarData, err := repo.FindAvatarData(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindAvatarData: %v", err)
	}
	if avatarData != dataURI {
		t.Errorf("expected %q, got %q", dataURI, avatarData)
	}

	found := assert.Must(repo.Find(ctx, created.ID))(t)
	if found.AvatarURL != "/avatar/"+created.ID {
		t.Errorf("expected avatar_url '/avatar/%s', got %q", created.ID, found.AvatarURL)
	}
}

func TestUserRepository_ClearAvatar(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	created := assert.Must(repo.Create(ctx, userapp.User{
		OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleMember,
	}))(t)

	assert.NoError(t, repo.SetAvatar(ctx, created.ID, "data:image/png;base64,abc="))

	if err := repo.ClearAvatar(ctx, created.ID); err != nil {
		t.Fatalf("ClearAvatar: %v", err)
	}

	avatarData, err := repo.FindAvatarData(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindAvatarData after clear: %v", err)
	}
	if avatarData != "" {
		t.Errorf("expected empty avatar_data after clear, got %q", avatarData)
	}

	found := assert.Must(repo.Find(ctx, created.ID))(t)
	if found.AvatarURL != "" {
		t.Errorf("expected empty avatar_url after clear, got %q", found.AvatarURL)
	}
}

func TestUserRepository_FindAvatarData_EmptyByDefault(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(db)
	ctx := context.Background()

	created := assert.Must(repo.Create(ctx, userapp.User{
		OIDCSubject: "s1", Email: "a@test.com", Name: "Alice", Role: userapp.RoleMember,
	}))(t)

	avatarData, err := repo.FindAvatarData(ctx, created.ID)
	if err != nil {
		t.Fatalf("FindAvatarData: %v", err)
	}
	if avatarData != "" {
		t.Errorf("expected empty avatar_data for new user, got %q", avatarData)
	}
}

func TestUserRepository_MarkOnboarded(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	repo := repository.NewUserRepository(database)
	ctx := context.Background()

	user, err := repo.Create(ctx, userapp.User{
		OIDCSubject: "sub-onboard-test",
		Email:       "onboard@example.com",
		Name:        "Onboard User",
		Role:        userapp.RoleMember,
	})
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}

	if user.OnboardedAt != nil {
		t.Fatal("expected OnboardedAt to be nil before onboarding")
	}

	if err := repo.MarkOnboarded(ctx, user.ID); err != nil {
		t.Fatalf("marking user as onboarded: %v", err)
	}

	updated, err := repo.Find(ctx, user.ID)
	if err != nil {
		t.Fatalf("finding user after onboarding: %v", err)
	}

	if updated.OnboardedAt == nil {
		t.Fatal("expected OnboardedAt to be set after onboarding")
	}

	firstOnboardedAt := *updated.OnboardedAt
	if err := repo.MarkOnboarded(ctx, user.ID); err != nil {
		t.Fatalf("second MarkOnboarded call: %v", err)
	}
	reread, err := repo.Find(ctx, user.ID)
	if err != nil {
		t.Fatalf("finding user after second MarkOnboarded: %v", err)
	}
	if reread.OnboardedAt == nil || !reread.OnboardedAt.Equal(firstOnboardedAt) {
		t.Errorf("expected OnboardedAt to be stable on second call, got %v (want %v)", reread.OnboardedAt, firstOnboardedAt)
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
