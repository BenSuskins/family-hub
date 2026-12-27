package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"

	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	shoppingdomain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/google/uuid"
)

func TestRestockAndStockChangePreserveBothUpdates(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	user, err := repository.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "restock-stock-race", Email: "restock-stock@example.com", Name: "Member", Role: userapp.RoleMember})
	assert.NoError(t, err)
	inventory := repository.NewInventoryRepository(database)
	area, err := inventory.CreateArea(ctx, inventorydomain.Area{Name: "Pantry", CreatedByUserID: user.ID})
	assert.NoError(t, err)
	shopping := shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, time.Now)
	stock := inventoryapp.NewStockService(inventory)
	for iteration := range 8 {
		item, err := inventory.CreateItem(ctx, inventorydomain.Item{AreaID: area.ID, Name: fmt.Sprintf("Item %d", iteration), TrackingMode: inventorydomain.TrackingModeCount, Quantity: 5, CreatedByUserID: user.ID})
		assert.NoError(t, err)
		entry, err := shopping.Create(ctx, item.Name, &item.ID)
		assert.NoError(t, err)
		purchased := true
		entry, err = shopping.Update(ctx, entry.ID, shoppingdomain.Change{Version: entry.Version, Purchased: &purchased})
		if err != nil || entry.PurchaseID == nil {
			t.Fatalf("purchase %+v: %v", entry, err)
		}
		quantity, delta := 2, int64(3)
		request := shoppingdomain.Restock{PurchaseID: *entry.PurchaseID, Quantity: &quantity}
		runTogether(ctx, t,
			func() error { _, err := shopping.Restock(ctx, entry.ID, request); return err },
			func() error {
				_, err := stock.Update(ctx, item.ID, inventorydomain.StockChange{QuantityDelta: &delta})
				return err
			},
		)
		updated, err := inventory.FindItemByID(ctx, item.ID)
		if err != nil || updated.Quantity != 10 {
			t.Fatalf("stock %+v: %v", updated, err)
		}
		assert.Must(shopping.Restock(ctx, entry.ID, request))(t)
		updated, err = inventory.FindItemByID(ctx, item.ID)
		if err != nil || updated.Quantity != 10 {
			t.Fatalf("repeated restock changed stock %+v: %v", updated, err)
		}
	}
}

func runTogether(ctx context.Context, t *testing.T, operations ...func() error) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan error, len(operations))
	for _, operation := range operations {
		go func() { <-start; results <- operation() }()
	}
	close(start)
	for range operations {
		select {
		case err := <-results:
			assert.NoError(t, err)
		case <-ctx.Done():
			t.Fatalf("concurrent operations did not finish: %v", ctx.Err())
		}
	}
}
