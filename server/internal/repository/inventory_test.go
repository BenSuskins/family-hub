package repository_test

import (
	"context"
	"testing"

	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"

	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestInventoryRepository_AreaCRUD(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	created, err := invRepo.CreateArea(ctx, inventorydomain.Area{
		Name:            "Laundry cupboard",
		Icon:            "drop",
		Tint:            "blue",
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating area: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if created.Items == nil {
		t.Fatal("expected non-nil Items slice")
	}

	found, err := invRepo.FindAreaByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("finding area: %v", err)
	}
	if found.Name != "Laundry cupboard" || found.Icon != "drop" || found.Tint != "blue" {
		t.Errorf("unexpected area: %+v", found)
	}

	found.Name = "Utility room"
	found.Icon = "sparkles"
	found.Tint = "green"
	if err := invRepo.UpdateArea(ctx, found); err != nil {
		t.Fatalf("updating area: %v", err)
	}
	updated, err := invRepo.FindAreaByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("re-finding area: %v", err)
	}
	if updated.Name != "Utility room" || updated.Icon != "sparkles" || updated.Tint != "green" {
		t.Errorf("update not persisted: %+v", updated)
	}

	if err := invRepo.DeleteArea(ctx, created.ID); err != nil {
		t.Fatalf("deleting area: %v", err)
	}
	if _, err := invRepo.FindAreaByID(ctx, created.ID); err == nil {
		t.Fatal("expected error finding deleted area")
	}
}

func TestInventoryRepository_CreateAreaDefaults(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	created, err := invRepo.CreateArea(ctx, inventorydomain.Area{
		Name:            "Shed",
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating area: %v", err)
	}
	if created.Icon != "box" || created.Tint != "blue" {
		t.Errorf("expected default icon 'box' and tint 'blue', got icon=%q tint=%q", created.Icon, created.Tint)
	}
}

func TestInventoryRepository_ItemCRUD(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	area, err := invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Bathroom", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatalf("creating area: %v", err)
	}

	item, err := invRepo.CreateItem(ctx, inventorydomain.Item{
		AreaID:          area.ID,
		Name:            "Toilet roll",
		Quantity:        12,
		Unit:            "rolls",
		LowAt:           8,
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating item: %v", err)
	}
	if item.ID == "" {
		t.Fatal("expected non-empty item ID")
	}

	found, err := invRepo.FindItemByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("finding item: %v", err)
	}
	if found.TrackingMode != inventorydomain.TrackingModeCount || found.Quantity != 12 || found.Unit != "rolls" || found.LowAt != 8 {
		t.Errorf("unexpected item: %+v", found)
	}

	found.Quantity = 3
	if err := invRepo.UpdateItem(ctx, found); err != nil {
		t.Fatalf("updating item: %v", err)
	}
	updated, err := invRepo.FindItemByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("re-finding item: %v", err)
	}
	if updated.Quantity != 3 {
		t.Errorf("expected quantity 3, got %d", updated.Quantity)
	}

	if err := invRepo.DeleteItem(ctx, item.ID); err != nil {
		t.Fatalf("deleting item: %v", err)
	}
	if _, err := invRepo.FindItemByID(ctx, item.ID); err == nil {
		t.Fatal("expected error finding deleted item")
	}
}

func TestInventoryRepository_FindAllAreasNestsItems(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	laundry := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Laundry", CreatedByUserID: user.ID}))(t)
	pantry := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Pantry", CreatedByUserID: user.ID}))(t)

	if _, err := invRepo.CreateItem(ctx, inventorydomain.Item{AreaID: laundry.ID, Name: "Pods", Quantity: 45, Unit: "pods", LowAt: 20, CreatedByUserID: user.ID}); err != nil {
		t.Fatalf("creating item: %v", err)
	}
	if _, err := invRepo.CreateItem(ctx, inventorydomain.Item{AreaID: pantry.ID, Name: "Pasta", Quantity: 6, Unit: "packs", LowAt: 3, CreatedByUserID: user.ID}); err != nil {
		t.Fatalf("creating item: %v", err)
	}
	if _, err := invRepo.CreateItem(ctx, inventorydomain.Item{AreaID: pantry.ID, Name: "Olive oil", Quantity: 1, Unit: "bottles", LowAt: 2, CreatedByUserID: user.ID}); err != nil {
		t.Fatalf("creating item: %v", err)
	}

	areas, err := invRepo.FindAllAreas(ctx)
	if err != nil {
		t.Fatalf("finding all areas: %v", err)
	}
	if len(areas) != 2 {
		t.Fatalf("expected 2 areas, got %d", len(areas))
	}

	byName := map[string]inventorydomain.Area{}
	for _, a := range areas {
		byName[a.Name] = a
	}
	if got := len(byName["Laundry"].Items); got != 1 {
		t.Errorf("expected 1 laundry item, got %d", got)
	}
	if got := len(byName["Pantry"].Items); got != 2 {
		t.Errorf("expected 2 pantry items, got %d", got)
	}
}

func TestInventoryRepository_DeleteAreaCascadesItems(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	area := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Cleaning closet", CreatedByUserID: user.ID}))(t)
	item, err := invRepo.CreateItem(ctx, inventorydomain.Item{AreaID: area.ID, Name: "Bin bags", Quantity: 40, Unit: "bags", LowAt: 20, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatalf("creating item: %v", err)
	}

	if err := invRepo.DeleteArea(ctx, area.ID); err != nil {
		t.Fatalf("deleting area: %v", err)
	}
	if _, err := invRepo.FindItemByID(ctx, item.ID); err == nil {
		t.Fatal("expected item to be cascade-deleted with its area")
	}
}

func TestInventoryRepository_QuantityClampsAtZero(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	area := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Shed", CreatedByUserID: user.ID}))(t)

	created, err := invRepo.CreateItem(ctx, inventorydomain.Item{AreaID: area.ID, Name: "Screws", Quantity: -5, LowAt: -1, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatalf("creating item: %v", err)
	}
	if created.Quantity != 0 || created.LowAt != 0 {
		t.Errorf("expected negatives clamped to 0, got quantity=%d lowAt=%d", created.Quantity, created.LowAt)
	}

	created.Quantity = -3
	if err := invRepo.UpdateItem(ctx, created); err != nil {
		t.Fatalf("updating item: %v", err)
	}
	updated := assert.Must(invRepo.FindItemByID(ctx, created.ID))(t)
	if updated.Quantity != 0 {
		t.Errorf("expected quantity clamped to 0 on update, got %d", updated.Quantity)
	}
}

func TestInventoryRepository_LevelItem(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	area := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Laundry", CreatedByUserID: user.ID}))(t)

	created, err := invRepo.CreateItem(ctx, inventorydomain.Item{
		AreaID:          area.ID,
		Name:            "Fabric softener",
		TrackingMode:    inventorydomain.TrackingModeLevel,
		Level:           40,
		LowAt:           20,
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating level item: %v", err)
	}

	found, err := invRepo.FindItemByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("finding level item: %v", err)
	}
	if found.TrackingMode != inventorydomain.TrackingModeLevel || found.Level != 40 || found.LowAt != 20 {
		t.Errorf("level item not persisted: %+v", found)
	}
}

func TestInventoryRepository_LevelClampsToHundred(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	invRepo := repository.NewInventoryRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)
	area := assert.Must(invRepo.CreateArea(ctx, inventorydomain.Area{Name: "Laundry", CreatedByUserID: user.ID}))(t)

	created, err := invRepo.CreateItem(ctx, inventorydomain.Item{
		AreaID:          area.ID,
		Name:            "Bleach",
		TrackingMode:    inventorydomain.TrackingModeLevel,
		Level:           150,
		LowAt:           200,
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating level item: %v", err)
	}
	if created.Level != 100 || created.LowAt != 100 {
		t.Errorf("expected level and lowAt clamped to 100, got level=%d lowAt=%d", created.Level, created.LowAt)
	}

	created.Level = -5
	if err := invRepo.UpdateItem(ctx, created); err != nil {
		t.Fatalf("updating level item: %v", err)
	}
	updated := assert.Must(invRepo.FindItemByID(ctx, created.ID))(t)
	if updated.Level != 0 {
		t.Errorf("expected level clamped to 0 on update, got %d", updated.Level)
	}
}

func TestModifyStockRetriesWhenAnotherWriteWins(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	users := repository.NewUserRepository(db)
	repo := repository.NewInventoryRepository(db)
	ctx := context.Background()
	user := createTestUser(t, users)
	area, err := repo.CreateArea(ctx, inventorydomain.Area{Name: "Pantry", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	item, err := repo.CreateItem(ctx, inventorydomain.Item{AreaID: area.ID, Name: "Rice", TrackingMode: inventorydomain.TrackingModeCount, Quantity: 5, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	saved, err := repo.ModifyStock(ctx, item.ID, func(current inventorydomain.Stock) (inventorydomain.Stock, error) {
		attempts++
		if attempts == 1 {
			concurrent := current.Snapshot()
			concurrent.Quantity += 5
			if err := repo.UpdateItem(ctx, concurrent); err != nil {
				return inventorydomain.Stock{}, err
			}
		}
		delta := int64(1)
		return current.Change(inventorydomain.StockChange{QuantityDelta: &delta})
	})
	if err != nil || attempts != 2 || saved.Quantity != 11 {
		t.Fatalf("saved=%+v attempts=%d err=%v", saved, attempts, err)
	}
}

func TestModifyStockPreservesLegacyValues(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	user := createTestUser(t, repository.NewUserRepository(database))
	repo := repository.NewInventoryRepository(database)
	area, err := repo.CreateArea(ctx, inventorydomain.Area{Name: "Pantry", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	item, err := repo.CreateItem(ctx, inventorydomain.Item{AreaID: area.ID, Name: "Milk", TrackingMode: inventorydomain.TrackingModeCount, Quantity: 4, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `UPDATE inventory_items SET low_at = -3 WHERE id = ?`, item.ID); err != nil {
		t.Fatal(err)
	}
	delta := int64(2)
	result, err := inventoryapp.NewStockService(repo).Update(ctx, item.ID, inventorydomain.StockChange{QuantityDelta: &delta})
	if err != nil {
		t.Fatal(err)
	}
	if result.Quantity != 6 || result.LowAt != -3 {
		t.Fatalf("legacy values changed: %+v", result)
	}
	persisted, err := repo.FindItemByID(ctx, item.ID)
	if err != nil || persisted.Quantity != 6 || persisted.LowAt != -3 {
		t.Fatalf("persisted legacy values: %+v, %v", persisted, err)
	}
}
