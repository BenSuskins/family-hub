package sqlite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestChoreTransactionRollsBackWrites(t *testing.T) {
	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(ctx, userapp.User{OIDCSubject: "transaction-user", Email: "transaction@example.com", Name: "Transaction", Role: userapp.RoleMember})
	assert.NoError(t, err)
	store := sqlite.NewChoreRepository(database)
	task, err := store.Create(ctx, choreapp.Chore{Name: "Before", CreatedByUserID: user.ID, Status: choredomain.StatusPending})
	assert.NoError(t, err)
	failure := errors.New("cancel transaction")
	err = store.Transact(ctx, func(chores choreapp.ChoreRepository, assignments choreapp.ChoreAssignmentRepository, users choreapp.UserRepository, series choreapp.ChoreSeriesRepository) error {
		task.Name = "After"
		if err := chores.Update(ctx, task); err != nil {
			return err
		}
		if _, err := assignments.Create(ctx, choreapp.ChoreAssignment{ChoreID: task.ID, UserID: user.ID, Status: choreapp.AssignmentStatusAssigned}); err != nil {
			return err
		}
		if _, err := series.Create(ctx, choreapp.ChoreSeries{ID: task.ID, Name: "Definition", CreatedByUserID: user.ID}); err != nil {
			return err
		}
		if _, err := users.FindCandidateIDs(ctx); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("expected transaction failure, got %v", err)
	}
	persisted, err := store.FindByID(ctx, task.ID)
	assert.NoError(t, err)
	if persisted.Name != "Before" {
		t.Fatalf("chore update committed: %q", persisted.Name)
	}
	records, err := sqlite.NewChoreAssignmentRepository(database).FindByChoreID(ctx, task.ID)
	assert.NoError(t, err)
	if len(records) != 0 {
		t.Fatal("assignment committed")
	}
	definition, err := sqlite.NewChoreSeriesRepository(database).FindByID(ctx, task.ID)
	assert.NoError(t, err)
	if definition != nil {
		t.Fatal("definition committed")
	}
	persistedUser, err := users.Find(ctx, user.ID)
	assert.NoError(t, err)
	if persistedUser.Role != userapp.RoleMember {
		t.Fatal("user role committed")
	}
}
