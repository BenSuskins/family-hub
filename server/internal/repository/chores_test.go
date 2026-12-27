package repository_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func createTestUser(t *testing.T, repo *repository.SQLiteUserRepository) userapp.User {
	t.Helper()
	user, err := repo.Create(context.Background(), userapp.User{
		OIDCSubject: "sub-" + time.Now().String(),
		Email:       "test@example.com",
		Name:        "Test User",
		Role:        userapp.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}
	return user
}

// makeChoreSeries creates a chore_series row so occurrences can reference it
// (the recurrence rule and the chores.series_id foreign key live there as of
// migration 016). Returns the series id.
func makeChoreSeries(t *testing.T, db *sql.DB, createdBy string, rule choreapp.ChoreSeries) string {
	t.Helper()
	rule.CreatedByUserID = createdBy
	created, err := repository.NewChoreSeriesRepository(db).Create(context.Background(), rule)
	if err != nil {
		t.Fatalf("creating chore series: %v", err)
	}
	return created.ID
}

func TestChoreRepository_CreateAndFindByID(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(database)
	choreRepo := repository.NewChoreRepository(database)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	// The recurrence rule lives on the series; FindByID projects it back.
	seriesID := makeChoreSeries(t, database, user.ID, choreapp.ChoreSeries{
		Name: "Clean kitchen", RecurrenceType: choredomain.RecurrenceWeekly, RecurrenceValue: `{"interval": 1}`,
	})

	dueDate := time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)
	chore := choreapp.Chore{
		Name:            "Clean kitchen",
		Description:     "Wipe counters and mop",
		CreatedByUserID: user.ID,
		DueDate:         &dueDate,
		SeriesID:        &seriesID,
	}

	created, err := choreRepo.Create(ctx, chore)
	if err != nil {
		t.Fatalf("creating chore: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if created.Status != choredomain.StatusPending {
		t.Errorf("expected pending status, got '%s'", created.Status)
	}

	found, err := choreRepo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("finding chore: %v", err)
	}
	if found.Name != "Clean kitchen" {
		t.Errorf("expected name 'Clean kitchen', got '%s'", found.Name)
	}
	if found.RecurrenceType != choredomain.RecurrenceWeekly {
		t.Errorf("expected weekly recurrence from series, got '%s'", found.RecurrenceType)
	}

	// A chore with no series resolves to a non-recurring rule.
	plain := assert.Must(choreRepo.Create(ctx, choreapp.Chore{Name: "One off", CreatedByUserID: user.ID}))(t)
	foundPlain := assert.Must(choreRepo.FindByID(ctx, plain.ID))(t)
	if foundPlain.RecurrenceType != choredomain.RecurrenceNone {
		t.Errorf("expected none recurrence for seriesless chore, got '%s'", foundPlain.RecurrenceType)
	}
}

func TestChoreRepository_CountBySeries(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(database)
	choreRepo := repository.NewChoreRepository(database)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	seriesID := makeChoreSeries(t, database, user.ID, choreapp.ChoreSeries{Name: "S", RecurrenceType: choredomain.RecurrenceDaily})
	for _, status := range []choredomain.Status{choredomain.StatusCompleted, choredomain.StatusSkipped, choredomain.StatusPending, choredomain.StatusSuperseded} {
		if _, err := choreRepo.Create(ctx, choreapp.Chore{Name: "S", CreatedByUserID: user.ID, SeriesID: &seriesID, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{Name: "Other", CreatedByUserID: user.ID}))(t)

	count, err := choreRepo.CountBySeries(ctx, seriesID)
	if err != nil {
		t.Fatalf("CountBySeries: %v", err)
	}
	if count != 3 {
		t.Errorf("expected 3 chores in series, got %d", count)
	}
}

func TestChoreRepository_FindAll_WithFilters(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Pending chore", CreatedByUserID: user.ID,
		Status: choredomain.StatusPending,
	}))(t)
	completedChore := choreapp.Chore{
		Name: "Completed chore", CreatedByUserID: user.ID,
	}
	created := assert.Must(choreRepo.Create(ctx, completedChore))(t)
	now := time.Now()
	created.Status = choredomain.StatusCompleted
	created.CompletedAt = &now
	assert.NoError(t, choreRepo.Update(ctx, created))

	pending := choredomain.StatusPending
	chores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{Status: &pending})
	if err != nil {
		t.Fatalf("finding chores: %v", err)
	}
	if len(chores) != 1 {
		t.Fatalf("expected 1 pending chore, got %d", len(chores))
	}
	if chores[0].Name != "Pending chore" {
		t.Errorf("expected 'Pending chore', got '%s'", chores[0].Name)
	}
}

func TestChoreRepository_Update(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	created := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Original", CreatedByUserID: user.ID,
	}))(t)

	created.Name = "Updated"
	if err := choreRepo.Update(ctx, created); err != nil {
		t.Fatalf("updating chore: %v", err)
	}

	found := assert.Must(choreRepo.FindByID(ctx, created.ID))(t)
	if found.Name != "Updated" {
		t.Errorf("expected 'Updated', got '%s'", found.Name)
	}
}

func TestChoreRepository_Delete(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	created := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "To Delete", CreatedByUserID: user.ID,
	}))(t)

	if err := choreRepo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("deleting chore: %v", err)
	}

	_, err := choreRepo.FindByID(ctx, created.ID)
	if err == nil {
		t.Fatal("expected error finding deleted chore")
	}
}

func TestChoreRepository_FindAll_WithStatuses(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Pending chore", CreatedByUserID: user.ID,
		Status: choredomain.StatusPending,
	}))(t)
	overdue := choreapp.Chore{
		Name: "Overdue chore", CreatedByUserID: user.ID,
	}
	created := assert.Must(choreRepo.Create(ctx, overdue))(t)
	created.Status = choredomain.StatusOverdue
	assert.NoError(t, choreRepo.Update(ctx, created))

	completed := choreapp.Chore{
		Name: "Completed chore", CreatedByUserID: user.ID,
	}
	createdCompleted := assert.Must(choreRepo.Create(ctx, completed))(t)
	now := time.Now()
	createdCompleted.Status = choredomain.StatusCompleted
	createdCompleted.CompletedAt = &now
	assert.NoError(t, choreRepo.Update(ctx, createdCompleted))

	chores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{
		Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue},
	})
	if err != nil {
		t.Fatalf("finding chores: %v", err)
	}
	if len(chores) != 2 {
		t.Fatalf("expected 2 chores (pending+overdue), got %d", len(chores))
	}
	for _, chore := range chores {
		if chore.Status != choredomain.StatusPending && chore.Status != choredomain.StatusOverdue {
			t.Errorf("unexpected status: %s", chore.Status)
		}
	}
}

func TestChoreRepository_FindAll_WithOrderBy(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	earlier := time.Now().Add(-2 * time.Hour)
	later := time.Now().Add(-1 * time.Hour)

	first := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "First completed", CreatedByUserID: user.ID,
	}))(t)
	first.Status = choredomain.StatusCompleted
	first.CompletedAt = &earlier
	assert.NoError(t, choreRepo.Update(ctx, first))

	second := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Second completed", CreatedByUserID: user.ID,
	}))(t)
	second.Status = choredomain.StatusCompleted
	second.CompletedAt = &later
	assert.NoError(t, choreRepo.Update(ctx, second))

	chores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{
		Statuses: []choredomain.Status{choredomain.StatusCompleted},
		OrderBy:  choreapp.OrderCompleted,
	})
	if err != nil {
		t.Fatalf("finding chores: %v", err)
	}
	if len(chores) != 2 {
		t.Fatalf("expected 2 chores, got %d", len(chores))
	}
	if chores[0].Name != "Second completed" {
		t.Errorf("expected 'Second completed' first, got '%s'", chores[0].Name)
	}
	if chores[1].Name != "First completed" {
		t.Errorf("expected 'First completed' second, got '%s'", chores[1].Name)
	}
}

func TestChoreRepository_FindAll_WithLimit(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	for i := 0; i < 5; i++ {
		assert.Must(choreRepo.Create(ctx, choreapp.Chore{
			Name:            "Chore " + time.Now().String(),
			CreatedByUserID: user.ID,
			Status:          choredomain.StatusPending,
		}))(t)
	}

	chores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{Limit: 3})
	if err != nil {
		t.Fatalf("finding chores with limit: %v", err)
	}
	if len(chores) != 3 {
		t.Errorf("expected 3 chores with limit, got %d", len(chores))
	}

	allChores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{})
	if err != nil {
		t.Fatalf("finding all chores: %v", err)
	}
	if len(allChores) != 5 {
		t.Errorf("expected 5 chores without limit, got %d", len(allChores))
	}
}

func TestChoreRepository_FindAll_LimitZeroReturnsAll(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	for i := 0; i < 4; i++ {
		assert.Must(choreRepo.Create(ctx, choreapp.Chore{
			Name:            "Chore " + time.Now().String(),
			CreatedByUserID: user.ID,
			Status:          choredomain.StatusPending,
		}))(t)
	}

	chores, err := choreRepo.FindAll(ctx, choreapp.ChoreFilter{Limit: 0})
	if err != nil {
		t.Fatalf("finding chores with limit 0: %v", err)
	}
	if len(chores) != 4 {
		t.Errorf("expected 4 chores with limit 0 (no limit), got %d", len(chores))
	}
}

func TestChoreRepository_CountByStatusAndUser(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	choreRepo := repository.NewChoreRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Chore 1", CreatedByUserID: user.ID,
		AssignedToUserID: &user.ID, Status: choredomain.StatusPending,
	}))(t)
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name: "Chore 2", CreatedByUserID: user.ID,
		AssignedToUserID: &user.ID, Status: choredomain.StatusPending,
	}))(t)

	count, err := choreRepo.CountByStatusAndUser(ctx, choredomain.StatusPending, user.ID)
	if err != nil {
		t.Fatalf("counting chores: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 pending chores, got %d", count)
	}
}

type choreRepositoryFindAllOnlyNextPerSeriesCase struct {
	name             string
	setup            func(t *testing.T, repo *repository.SQLiteChoreRepository, userID string)
	wantCount        int
	wantEarliestDate *time.Time
}

func TestChoreRepository_FindAll_OnlyNextPerSeries(t *testing.T) {
	ctx := context.Background()

	seriesA := "series-a"
	seriesB := "series-b"

	day1 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2025, 1, 8, 0, 0, 0, 0, time.UTC)
	day3 := time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	day4 := time.Date(2025, 1, 22, 0, 0, 0, 0, time.UTC)

	mustCreate := func(t *testing.T, repo *repository.SQLiteChoreRepository, chore choreapp.Chore) {
		t.Helper()
		assert.Must(repo.Create(ctx, chore))(t)
	}

	tests := []choreRepositoryFindAllOnlyNextPerSeriesCase{
		{
			name: "multiple occurrences in one series returns only earliest",
			setup: func(t *testing.T, repo *repository.SQLiteChoreRepository, userID string) {
				mustCreate(t, repo, choreapp.Chore{Name: "Vacuum", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day2, Status: choredomain.StatusCompleted, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Vacuum", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day1, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Vacuum", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day3, Status: choredomain.StatusCompleted, RecurrenceType: choredomain.RecurrenceWeekly})
			},
			wantCount:        1,
			wantEarliestDate: &day1,
		},
		{
			name: "two separate series each return one row",
			setup: func(t *testing.T, repo *repository.SQLiteChoreRepository, userID string) {
				mustCreate(t, repo, choreapp.Chore{Name: "Dishes", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day1, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Dishes", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day2, Status: choredomain.StatusCompleted, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Laundry", CreatedByUserID: userID, SeriesID: &seriesB, DueDate: &day3, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Laundry", CreatedByUserID: userID, SeriesID: &seriesB, DueDate: &day4, Status: choredomain.StatusCompleted, RecurrenceType: choredomain.RecurrenceWeekly})
			},
			wantCount: 2,
		},
		{
			name: "non-recurring chores each appear independently",
			setup: func(t *testing.T, repo *repository.SQLiteChoreRepository, userID string) {
				mustCreate(t, repo, choreapp.Chore{Name: "One-off A", CreatedByUserID: userID, DueDate: &day1, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceNone})
				mustCreate(t, repo, choreapp.Chore{Name: "One-off B", CreatedByUserID: userID, DueDate: &day2, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceNone})
			},
			wantCount: 2,
		},
		{
			name: "mixed recurring and non-recurring correct deduplication",
			setup: func(t *testing.T, repo *repository.SQLiteChoreRepository, userID string) {
				mustCreate(t, repo, choreapp.Chore{Name: "Weekly clean", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day1, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Weekly clean", CreatedByUserID: userID, SeriesID: &seriesA, DueDate: &day2, Status: choredomain.StatusCompleted, RecurrenceType: choredomain.RecurrenceWeekly})
				mustCreate(t, repo, choreapp.Chore{Name: "Take out trash", CreatedByUserID: userID, DueDate: &day3, Status: choredomain.StatusPending, RecurrenceType: choredomain.RecurrenceNone})
			},
			wantCount: 2,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) { checkChoreRepositoryFindAllOnlyNextPerSeries(t, ctx, seriesA, seriesB, testCase) })
	}
}

func checkChoreRepositoryFindAllOnlyNextPerSeries(t *testing.T, ctx context.Context, seriesA string, seriesB string, testCase choreRepositoryFindAllOnlyNextPerSeriesCase) {
	database := testutil.NewTestDatabase(t)
	repo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + testCase.name,
		Email:       "test@example.com",
		Name:        "Test",
		Role:        userapp.RoleMember,
	})
	assert.NoError(t, err, "creating test user")

	// Series rows must exist for occurrences to reference them (FK).
	seriesRepo := repository.NewChoreSeriesRepository(database)
	for _, sid := range []string{seriesA, seriesB} {
		if _, err := seriesRepo.Create(ctx, choreapp.ChoreSeries{ID: sid, Name: "S", CreatedByUserID: user.ID, RecurrenceType: choredomain.RecurrenceWeekly}); err != nil {
			t.Fatalf("creating series %s: %v", sid, err)
		}
	}

	testCase.setup(t, repo, user.ID)

	results, err := repo.FindAll(ctx, choreapp.ChoreFilter{OnlyNextPerSeries: true, Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue}})
	assert.NoError(t, err, "FindAll")
	if len(results) != testCase.wantCount {
		t.Errorf("want %d chores, got %d", testCase.wantCount, len(results))
	}
	if testCase.wantEarliestDate != nil && len(results) >= 1 {
		if !results[0].DueDate.Equal(*testCase.wantEarliestDate) {
			t.Errorf("want earliest due date %v, got %v", *testCase.wantEarliestDate, results[0].DueDate)
		}
	}
}

func TestChoreRepositoryRejectsUnknownOrder(t *testing.T) {
	repo := repository.NewChoreRepository(testutil.NewTestDatabase(t))
	_, err := repo.FindAll(context.Background(), choreapp.ChoreFilter{OrderBy: choreapp.ChoreOrder("unknown")})
	if err == nil {
		t.Fatal("expected unknown order to be rejected")
	}
}
