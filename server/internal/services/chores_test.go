package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func setupChoreServiceWithSeries(t *testing.T) (
	*choreapp.ChoreService,
	*repository.SQLiteChoreRepository,
	*repository.SQLiteChoreAssignmentRepository,
	*repository.SQLiteUserRepository,
	*repository.SQLiteChoreSeriesRepository,
) {
	t.Helper()
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	assignmentRepo := repository.NewChoreAssignmentRepository(db)
	seriesRepo := repository.NewChoreSeriesRepository(db)
	service := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo)
	return service, choreRepo, assignmentRepo, userRepo, seriesRepo
}

func setupChoreService(t *testing.T) (
	*choreapp.ChoreService,
	*repository.SQLiteChoreRepository,
	*repository.SQLiteChoreAssignmentRepository,
	*repository.SQLiteUserRepository,
) {
	t.Helper()
	service, choreRepo, assignmentRepo, userRepo, _ := setupChoreServiceWithSeries(t)
	return service, choreRepo, assignmentRepo, userRepo
}

// newRecurringChore creates an anchor occurrence and a chore_series definition
// wired together (series.ID = occurrence.ID), as production code does. The
// recurrence rule comes from `series`; occurrence state (due date, assignee,
// status) from `occ`. Required now that the rule and the series_id foreign key
// live in chore_series.
func newRecurringChore(t *testing.T, choreRepo *repository.SQLiteChoreRepository, seriesRepo *repository.SQLiteChoreSeriesRepository, series choreapp.ChoreSeries, occ choreapp.Chore) choreapp.Chore {
	t.Helper()
	ctx := context.Background()
	occ.SeriesID = nil
	created, err := choreRepo.Create(ctx, occ)
	if err != nil {
		t.Fatalf("creating occurrence: %v", err)
	}
	series.ID = created.ID
	if series.CreatedByUserID == "" {
		series.CreatedByUserID = occ.CreatedByUserID
	}
	if _, err := seriesRepo.Create(ctx, series); err != nil {
		t.Fatalf("creating series: %v", err)
	}
	created.SeriesID = &created.ID
	if err := choreRepo.Update(ctx, created); err != nil {
		t.Fatalf("linking series: %v", err)
	}
	return created
}

func createUsers(t *testing.T, repo *repository.SQLiteUserRepository, count int) []userapp.User {
	t.Helper()
	ctx := context.Background()
	var users []userapp.User
	names := []string{"Alice", "Bob", "Charlie", "Diana"}
	for index := 0; index < count; index++ {
		user, err := repo.Create(ctx, userapp.User{
			OIDCSubject: "sub-" + names[index],
			Email:       names[index] + "@test.com",
			Name:        names[index],
			Role:        userapp.RoleMember,
		})
		if err != nil {
			t.Fatalf("creating user %s: %v", names[index], err)
		}
		users = append(users, user)
	}
	return users
}

func TestChoreService_AssignNextUser_RoundRobin(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 3)
	_ = users

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:              "Test Chore",
		CreatedByUserID:   users[0].ID,
		LastAssignedIndex: -1,
	}))(t)

	assigned1, err := service.AssignNextUser(ctx, chore)
	if err != nil {
		t.Fatalf("first assignment: %v", err)
	}
	if assigned1.AssignedToUserID == nil {
		t.Fatal("expected assignment")
	}

	chore2 := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:              "Test Chore 2",
		CreatedByUserID:   users[0].ID,
		LastAssignedIndex: assigned1.LastAssignedIndex,
	}))(t)

	assigned2, err := service.AssignNextUser(ctx, chore2)
	if err != nil {
		t.Fatalf("second assignment: %v", err)
	}

	if *assigned1.AssignedToUserID == *assigned2.AssignedToUserID {
		t.Error("round-robin should assign to different users")
	}
}

func TestChoreService_CompleteChore(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 2)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:             "Complete Me",
		CreatedByUserID:  users[0].ID,
		AssignedToUserID: &users[0].ID,
		Status:           choredomain.StatusPending,
	}))(t)

	if err := service.CompleteChore(ctx, chore.ID, users[0].ID); err != nil {
		t.Fatalf("completing chore: %v", err)
	}

	completed := assert.Must(choreRepo.FindByID(ctx, chore.ID))(t)
	if completed.Status != choredomain.StatusCompleted {
		t.Errorf("expected completed status, got '%s'", completed.Status)
	}
	if completed.CompletedAt == nil {
		t.Error("expected CompletedAt to be set")
	}
}

func TestChoreService_CompleteChore_AnyUser(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 2)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:             "Not Yours",
		CreatedByUserID:  users[0].ID,
		AssignedToUserID: &users[0].ID,
		Status:           choredomain.StatusPending,
	}))(t)

	if err := service.CompleteChore(ctx, chore.ID, users[1].ID); err != nil {
		t.Fatalf("any user should be able to complete a chore: %v", err)
	}

	completed := assert.Must(choreRepo.FindByID(ctx, chore.ID))(t)
	if completed.Status != choredomain.StatusCompleted {
		t.Errorf("expected completed status, got '%s'", completed.Status)
	}
	if completed.CompletedByUserID == nil || *completed.CompletedByUserID != users[1].ID {
		t.Error("expected CompletedByUserID to be users[1]")
	}
}

func TestChoreService_CompleteChore_AlreadyComplete(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 1)

	now := time.Now()
	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:             "Already Done",
		CreatedByUserID:  users[0].ID,
		AssignedToUserID: &users[0].ID,
		Status:           choredomain.StatusCompleted,
		CompletedAt:      &now,
	}))(t)

	err := service.CompleteChore(ctx, chore.ID, users[0].ID)
	if err == nil {
		t.Fatal("expected error completing already completed chore")
	}
	if !errors.Is(err, choreapp.ErrChoreAlreadyComplete) {
		t.Errorf("expected ErrChoreAlreadyComplete, got %v", err)
	}
}

func TestChoreService_CompleteChore_CreatesRecurrence(t *testing.T) {
	service, choreRepo, _, userRepo, seriesRepo := setupChoreServiceWithSeries(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 2)

	dueDate := time.Now()
	chore := newRecurringChore(t, choreRepo, seriesRepo,
		choreapp.ChoreSeries{RecurrenceType: choredomain.RecurrenceDaily, RecurrenceValue: `{"interval": 1}`, RecurOnComplete: true},
		choreapp.Chore{
			Name:             "Recurring",
			CreatedByUserID:  users[0].ID,
			AssignedToUserID: &users[0].ID,
			Status:           choredomain.StatusPending,
			DueDate:          &dueDate,
		})

	if err := service.CompleteChore(ctx, chore.ID, users[0].ID); err != nil {
		t.Fatalf("completing recurring chore: %v", err)
	}

	allChores := assert.Must(choreRepo.FindAll(ctx, choreapp.ChoreFilter{}))(t)
	pendingCount := 0
	for _, c := range allChores {
		if c.Status == choredomain.StatusPending {
			pendingCount++
		}
	}
	if pendingCount != 1 {
		t.Errorf("expected 1 new pending chore from recurrence, got %d", pendingCount)
	}
}

func TestChoreService_AssignNextUser_ScopedPool(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 3)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:              "Scoped Chore",
		CreatedByUserID:   users[0].ID,
		LastAssignedIndex: -1,
	}))(t)

	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{users[0].ID, users[2].ID}))

	assigned, err := service.AssignNextUser(ctx, chore)
	if err != nil {
		t.Fatalf("scoped assignment: %v", err)
	}
	if assigned.AssignedToUserID == nil {
		t.Fatal("expected assignment")
	}

	assignedID := *assigned.AssignedToUserID
	if assignedID != users[0].ID && assignedID != users[2].ID {
		t.Errorf("assigned to user %s who is not in the eligible pool", assignedID)
	}
	if assignedID == users[1].ID {
		t.Error("should not assign to user not in eligible pool")
	}
}

func TestChoreService_AssignNextUser_PoolChange(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 3)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:              "Pool Change Chore",
		CreatedByUserID:   users[0].ID,
		LastAssignedIndex: -1,
	}))(t)

	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{users[0].ID}))

	assigned, err := service.AssignNextUser(ctx, chore)
	if err != nil {
		t.Fatalf("first assignment: %v", err)
	}
	if *assigned.AssignedToUserID != users[0].ID {
		t.Errorf("expected assignment to users[0], got %s", *assigned.AssignedToUserID)
	}

	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore.ID, []string{users[1].ID, users[2].ID}))

	chore2 := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:              "Pool Change Chore 2",
		CreatedByUserID:   users[0].ID,
		LastAssignedIndex: assigned.LastAssignedIndex,
	}))(t)
	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, chore2.ID, []string{users[1].ID, users[2].ID}))

	assigned2, err := service.AssignNextUser(ctx, chore2)
	if err != nil {
		t.Fatalf("second assignment after pool change: %v", err)
	}
	if assigned2.AssignedToUserID == nil {
		t.Fatal("expected assignment")
	}
	assignedID := *assigned2.AssignedToUserID
	if assignedID != users[1].ID && assignedID != users[2].ID {
		t.Errorf("assigned to user %s who is not in the new eligible pool", assignedID)
	}
}

func TestChoreService_AssignNextUser_AllOverdueStillRotates(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()
	users := createUsers(t, userRepo, 2)

	// Every user already has an overdue chore, so the zero-overdue preference
	// can never be satisfied.
	past := time.Now().AddDate(0, 0, -1)
	for _, u := range users {
		uid := u.ID
		assert.Must(choreRepo.Create(ctx, choreapp.Chore{
			Name:             "Old",
			CreatedByUserID:  u.ID,
			AssignedToUserID: &uid,
			DueDate:          &past,
			Status:           choredomain.StatusOverdue,
		}))(t)
	}

	firstOccurrence := assert.Must(choreRepo.Create(ctx, choreapp.Chore{Name: "A", CreatedByUserID: users[0].ID, LastAssignedIndex: -1}))(t)
	firstAssignment, err := service.AssignNextUser(ctx, firstOccurrence)
	if err != nil {
		t.Fatalf("first assign: %v", err)
	}

	secondOccurrence := assert.Must(choreRepo.Create(ctx, choreapp.Chore{Name: "B", CreatedByUserID: users[0].ID, LastAssignedIndex: firstAssignment.LastAssignedIndex}))(t)
	a2, err := service.AssignNextUser(ctx, secondOccurrence)
	if err != nil {
		t.Fatalf("second assign: %v", err)
	}

	if *firstAssignment.AssignedToUserID == *a2.AssignedToUserID {
		t.Error("rotation should still advance when every candidate is overdue")
	}
}

func TestChoreService_CompleteChore_UsesSeriesRule(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	assignmentRepo := repository.NewChoreAssignmentRepository(db)
	seriesRepo := repository.NewChoreSeriesRepository(db)
	service := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo)
	ctx := context.Background()

	users := createUsers(t, userRepo, 2)

	seriesID := "s-rule"
	assert.Must(seriesRepo.Create(ctx, choreapp.ChoreSeries{
		ID:              seriesID,
		Name:            "Daily",
		CreatedByUserID: users[0].ID,
		RecurrenceType:  choredomain.RecurrenceDaily,
		RecurrenceValue: `{"interval":1}`,
		RecurOnComplete: true,
	}))(t)

	now := time.Now()
	uid := users[0].ID
	// The occurrence's own rule columns are stale (look non-recurring); only the
	// series says it recurs. Completion must honor the series rule.
	occ := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:             "Daily",
		CreatedByUserID:  users[0].ID,
		AssignedToUserID: &uid,
		SeriesID:         &seriesID,
		DueDate:          &now,
		Status:           choredomain.StatusPending,
		RecurrenceType:   choredomain.RecurrenceNone,
	}))(t)

	if err := service.CompleteChore(ctx, occ.ID, users[0].ID); err != nil {
		t.Fatalf("complete: %v", err)
	}

	pending := assert.Must(choreRepo.FindAll(ctx, choreapp.ChoreFilter{
		Statuses: []choredomain.Status{choredomain.StatusPending},
	}))(t)
	if len(pending) == 0 {
		t.Error("series rule should have created a next occurrence despite stale occurrence rule columns")
	}
}

func TestChoreService_Assignment_UsesSeriesPoolAndCursor(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	assignmentRepo := repository.NewChoreAssignmentRepository(db)
	seriesRepo := repository.NewChoreSeriesRepository(db)
	service := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo)
	ctx := context.Background()

	users := createUsers(t, userRepo, 3)

	seriesID := "s1"
	assert.Must(seriesRepo.Create(ctx, choreapp.ChoreSeries{
		ID:              seriesID,
		Name:            "X",
		CreatedByUserID: users[0].ID,
		RecurrenceType:  choredomain.RecurrenceDaily,
	}))(t)
	assert.NoError(t, seriesRepo.SetEligibleAssignees(ctx, seriesID, []string{users[1].ID}))

	firstOccurrence := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "occ1", CreatedByUserID: users[0].ID, SeriesID: &seriesID, LastAssignedIndex: -1,
	}))(t)
	// Give the occurrence a DIFFERENT per-chore pool to prove the series wins.
	assert.NoError(t, choreRepo.SetEligibleAssignees(ctx, firstOccurrence.ID, []string{users[0].ID, users[2].ID}))

	firstAssignment, err := service.AssignNextUser(ctx, firstOccurrence)
	if err != nil {
		t.Fatalf("assign occ1: %v", err)
	}
	if *firstAssignment.AssignedToUserID != users[1].ID {
		t.Errorf("series pool must be authoritative; expected users[1], got %s", *firstAssignment.AssignedToUserID)
	}

	series := assert.Must(seriesRepo.FindByID(ctx, seriesID))(t)
	if series.RotationCursorUserID == nil || *series.RotationCursorUserID != users[1].ID {
		t.Errorf("rotation cursor should advance to users[1], got %v", series.RotationCursorUserID)
	}

	firstAssignment.Status = choredomain.StatusCompleted
	if err := choreRepo.Update(ctx, firstAssignment); err != nil {
		t.Fatal(err)
	}
	assert.NoError(t, seriesRepo.SetEligibleAssignees(ctx, seriesID, []string{users[0].ID, users[1].ID, users[2].ID}))
	secondOccurrence := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "occ2", CreatedByUserID: users[0].ID, SeriesID: &seriesID, LastAssignedIndex: -1,
	}))(t)
	a2, err := service.AssignNextUser(ctx, secondOccurrence)
	if err != nil {
		t.Fatalf("assign occ2: %v", err)
	}
	if *a2.AssignedToUserID == users[1].ID {
		t.Errorf("rotation should advance past the cursor user, but stayed on users[1]")
	}
}

func TestChoreService_UpdateOverdueChores(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 1)

	pastDate := time.Now().AddDate(0, 0, -2)
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Overdue",
		CreatedByUserID: users[0].ID,
		DueDate:         &pastDate,
		Status:          choredomain.StatusPending,
	}))(t)

	if err := service.UpdateOverdueChores(ctx); err != nil {
		t.Fatalf("updating overdue: %v", err)
	}

	allChores := assert.Must(choreRepo.FindAll(ctx, choreapp.ChoreFilter{}))(t)
	for _, c := range allChores {
		if c.Name == "Overdue" && c.Status != choredomain.StatusOverdue {
			t.Errorf("expected overdue status, got '%s'", c.Status)
		}
	}
}

func TestChoreService_UpdateOverdueChores_DoesNotRewriteAlreadyOverdue(t *testing.T) {
	service, choreRepo, _, userRepo := setupChoreService(t)
	ctx := context.Background()

	users := createUsers(t, userRepo, 1)

	pastDate := time.Now().AddDate(0, 0, -2)
	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Overdue",
		CreatedByUserID: users[0].ID,
		DueDate:         &pastDate,
		Status:          choredomain.StatusPending,
	}))(t)

	if err := service.UpdateOverdueChores(ctx); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	afterFirst := assert.Must(choreRepo.FindByID(ctx, chore.ID))(t)
	if afterFirst.Status != choredomain.StatusOverdue {
		t.Fatalf("expected overdue after first pass, got %s", afterFirst.Status)
	}

	// Second pass must be a no-op: the row is already overdue, so updated_at
	// must not move (no write amplification).
	if err := service.UpdateOverdueChores(ctx); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	afterSecond := assert.Must(choreRepo.FindByID(ctx, chore.ID))(t)
	if !afterSecond.UpdatedAt.Equal(afterFirst.UpdatedAt) {
		t.Errorf("already-overdue chore was rewritten: updated_at moved from %v to %v",
			afterFirst.UpdatedAt, afterSecond.UpdatedAt)
	}
}
