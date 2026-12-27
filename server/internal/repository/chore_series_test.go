package repository_test

import (
	"context"
	"testing"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func createTestUserNamed(t *testing.T, repo *repository.SQLiteUserRepository, name string) userapp.User {
	t.Helper()
	user, err := repo.Create(context.Background(), userapp.User{
		OIDCSubject: "sub-" + name,
		Email:       name + "@example.com",
		Name:        name,
		Role:        userapp.RoleMember,
	})
	if err != nil {
		t.Fatalf("creating test user %s: %v", name, err)
	}
	return user
}

func TestChoreSeriesRepository_CreateAndFindByID(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	seriesRepo := repository.NewChoreSeriesRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	until := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	count := 12
	cursor := user.ID
	created, err := seriesRepo.Create(ctx, choreapp.ChoreSeries{
		Name:                 "Bins",
		Description:          "Take the bins out",
		CreatedByUserID:      user.ID,
		RecurrenceType:       choredomain.RecurrenceWeekly,
		RecurrenceValue:      `{"interval":1}`,
		RecurOnComplete:      false,
		RecurrenceUntil:      &until,
		RecurrenceCount:      &count,
		RotationCursorUserID: &cursor,
	})
	if err != nil {
		t.Fatalf("creating series: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated id")
	}

	found, err := seriesRepo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("finding series: %v", err)
	}
	if found == nil {
		t.Fatal("expected series, got nil")
	}
	if found.Name != "Bins" || found.RecurrenceType != choredomain.RecurrenceWeekly {
		t.Errorf("unexpected series: %+v", found)
	}
	if found.RecurrenceUntil == nil || !found.RecurrenceUntil.Equal(until) {
		t.Errorf("recurrence_until round-trip failed: %v", found.RecurrenceUntil)
	}
	if found.RecurrenceCount == nil || *found.RecurrenceCount != count {
		t.Errorf("recurrence_count round-trip failed: %v", found.RecurrenceCount)
	}
	if found.RotationCursorUserID == nil || *found.RotationCursorUserID != cursor {
		t.Errorf("rotation cursor round-trip failed: %v", found.RotationCursorUserID)
	}
}

func TestChoreSeriesRepository_FindByID_NotFound(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	seriesRepo := repository.NewChoreSeriesRepository(db)

	found, err := seriesRepo.FindByID(context.Background(), "does-not-exist")
	if err != nil {
		t.Fatalf("expected nil error for missing series, got %v", err)
	}
	if found != nil {
		t.Errorf("expected nil series for missing id, got %+v", found)
	}
}

func TestChoreSeriesRepository_RotationCursorAndEligible(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	seriesRepo := repository.NewChoreSeriesRepository(db)
	ctx := context.Background()

	firstUser := createTestUserNamed(t, userRepo, "Ada")
	secondUser := createTestUserNamed(t, userRepo, "Bea")

	series, err := seriesRepo.Create(ctx, choreapp.ChoreSeries{
		Name:            "Dishes",
		CreatedByUserID: firstUser.ID,
		RecurrenceType:  choredomain.RecurrenceDaily,
	})
	if err != nil {
		t.Fatalf("creating series: %v", err)
	}

	if err := seriesRepo.SetEligibleAssignees(ctx, series.ID, []string{firstUser.ID, secondUser.ID}); err != nil {
		t.Fatalf("setting eligible: %v", err)
	}
	if err := seriesRepo.SetRotationCursor(ctx, series.ID, secondUser.ID); err != nil {
		t.Fatalf("setting cursor: %v", err)
	}

	found, err := seriesRepo.FindByID(ctx, series.ID)
	if err != nil {
		t.Fatalf("finding series: %v", err)
	}
	if len(found.EligibleAssignees) != 2 {
		t.Errorf("expected 2 eligible assignees, got %d", len(found.EligibleAssignees))
	}
	if found.RotationCursorUserID == nil || *found.RotationCursorUserID != secondUser.ID {
		t.Errorf("expected cursor %s, got %v", secondUser.ID, found.RotationCursorUserID)
	}

	if err := seriesRepo.MarkDeleted(ctx, series.ID); err != nil {
		t.Fatalf("mark deleted: %v", err)
	}
	found = assert.Must(seriesRepo.FindByID(ctx, series.ID))(t)
	if found.DeletedAt == nil {
		t.Error("expected deleted_at to be set after MarkDeleted")
	}
}
