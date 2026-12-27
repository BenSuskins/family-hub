package sqlite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	domain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestShoppingMissingReturnsDomainError(t *testing.T) {
	repo := sqlite.NewShoppingRepository(testutil.NewTestDatabase(t), sqlite.NewShoppingInventory)
	if err := repo.Delete(context.Background(), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}
