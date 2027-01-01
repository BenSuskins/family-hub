package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

const (
	inventoryAreaColumns = "id, name, icon, tint, created_by_user_id, created_at, updated_at"
	inventoryItemColumns = "id, area_id, name, tracking_mode, quantity, level, unit, low_at, created_by_user_id, created_at, updated_at"
)

type InventoryRepository struct {
	database *sql.DB
}

func NewInventoryRepository(database *sql.DB) *InventoryRepository {
	return &InventoryRepository{database: database}
}

// Load items in one query to avoid an N+1.
func (i *InventoryRepository) FindAllAreas(ctx context.Context) ([]inventorydomain.Area, error) {
	var areas []inventorydomain.Area
	err := sqlscan.Select(ctx, i.database, &areas,
		"SELECT "+inventoryAreaColumns+" FROM inventory_areas ORDER BY name ASC",
	)
	if err != nil {
		return nil, fmt.Errorf("finding inventory areas: %w", err)
	}
	if len(areas) == 0 {
		return areas, nil
	}
	index := map[string]int{}
	for position := range areas {
		areas[position].Items = []inventorydomain.Item{}
		index[areas[position].ID] = position
	}

	var items []inventorydomain.Item
	err = sqlscan.Select(ctx, i.database, &items,
		"SELECT "+inventoryItemColumns+" FROM inventory_items ORDER BY name ASC",
	)
	if err != nil {
		return nil, fmt.Errorf("finding inventory items: %w", err)
	}
	for _, item := range items {
		if position, ok := index[item.AreaID]; ok {
			areas[position].Items = append(areas[position].Items, item)
		}
	}
	return areas, nil
}

func (i *InventoryRepository) FindAreaByID(ctx context.Context, identifier string) (inventorydomain.Area, error) {
	var area inventorydomain.Area
	err := sqlscan.Get(ctx, i.database, &area,
		"SELECT "+inventoryAreaColumns+" FROM inventory_areas WHERE id = ?", identifier,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return inventorydomain.Area{}, inventorydomain.ErrAreaNotFound
	}
	if err != nil {
		return inventorydomain.Area{}, fmt.Errorf("finding inventory area by id: %w", err)
	}

	items, err := i.findItemsByArea(ctx, identifier)
	if err != nil {
		return inventorydomain.Area{}, err
	}
	area.Items = items
	return area, nil
}

func (i *InventoryRepository) CreateArea(ctx context.Context, area inventorydomain.Area) (inventorydomain.Area, error) {
	if area.ID == "" {
		area.ID = uuid.New().String()
	}
	if area.Icon == "" {
		area.Icon = "box"
	}
	if area.Tint == "" {
		area.Tint = "blue"
	}
	now := time.Now()
	area.CreatedAt = now
	area.UpdatedAt = now

	_, err := i.database.ExecContext(ctx,
		`INSERT INTO inventory_areas (id, name, icon, tint, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		area.ID, area.Name, area.Icon, area.Tint, area.CreatedByUserID, area.CreatedAt, area.UpdatedAt,
	)
	if err != nil {
		return inventorydomain.Area{}, fmt.Errorf("creating inventory area: %w", err)
	}
	if area.Items == nil {
		area.Items = []inventorydomain.Item{}
	}
	return area, nil
}

func (i *InventoryRepository) UpdateArea(ctx context.Context, area inventorydomain.Area) error {
	area.UpdatedAt = time.Now()
	_, err := i.database.ExecContext(ctx,
		`UPDATE inventory_areas SET name = ?, icon = ?, tint = ?, updated_at = ? WHERE id = ?`,
		area.Name, area.Icon, area.Tint, area.UpdatedAt, area.ID,
	)
	if err != nil {
		return fmt.Errorf("updating inventory area: %w", err)
	}
	return nil
}

func (i *InventoryRepository) DeleteArea(ctx context.Context, id string) error {
	_, err := i.database.ExecContext(ctx, "DELETE FROM inventory_areas WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting inventory area: %w", err)
	}
	return nil
}

func (i *InventoryRepository) FindItemByID(ctx context.Context, id string) (inventorydomain.Item, error) {
	var item inventorydomain.Item
	err := sqlscan.Get(ctx, i.database, &item,
		"SELECT "+inventoryItemColumns+" FROM inventory_items WHERE id = ?", id,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return inventorydomain.Item{}, inventorydomain.ErrItemNotFound
	}
	if err != nil {
		return inventorydomain.Item{}, fmt.Errorf("finding inventory item by id: %w", err)
	}
	return item, nil
}

func (i *InventoryRepository) CreateItem(ctx context.Context, item inventorydomain.Item) (inventorydomain.Item, error) {
	if item.ID == "" {
		item.ID = uuid.New().String()
	}
	item = inventorydomain.NormalizeItem(item)
	now := time.Now()
	item.CreatedAt = now
	item.UpdatedAt = now

	_, err := i.database.ExecContext(
		ctx,
		`INSERT INTO inventory_items (id, area_id, name, tracking_mode, quantity, level, unit, low_at, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID,
		item.AreaID,
		item.Name,
		item.TrackingMode,
		item.Quantity,
		item.Level,
		item.Unit,
		item.LowAt,
		item.CreatedByUserID,
		item.CreatedAt,
		item.UpdatedAt,
	)
	if err != nil {
		return inventorydomain.Item{}, fmt.Errorf("creating inventory item: %w", err)
	}
	return item, nil
}

func (i *InventoryRepository) UpdateItem(ctx context.Context, item inventorydomain.Item) error {
	item = inventorydomain.NormalizeItem(item)
	item.UpdatedAt = time.Now()
	_, err := i.database.ExecContext(
		ctx,
		`UPDATE inventory_items SET name = ?, tracking_mode = ?, quantity = ?, level = ?, unit = ?, low_at = ?, updated_at = ? WHERE id = ?`,
		item.Name,
		item.TrackingMode,
		item.Quantity,
		item.Level,
		item.Unit,
		item.LowAt,
		item.UpdatedAt,
		item.ID,
	)
	if err != nil {
		return fmt.Errorf("updating inventory item: %w", err)
	}
	return nil
}

func (i *InventoryRepository) DeleteItem(ctx context.Context, id string) error {
	_, err := i.database.ExecContext(ctx, "DELETE FROM inventory_items WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting inventory item: %w", err)
	}
	return nil
}

func (i *InventoryRepository) findItemsByArea(ctx context.Context, areaID string) ([]inventorydomain.Item, error) {
	items := []inventorydomain.Item{}
	err := sqlscan.Select(ctx, i.database, &items,
		"SELECT "+inventoryItemColumns+" FROM inventory_items WHERE area_id = ? ORDER BY name ASC", areaID,
	)
	if err != nil {
		return nil, fmt.Errorf("finding inventory items: %w", err)
	}
	return items, nil
}

func (i *InventoryRepository) ModifyStock(
	ctx context.Context,
	identifier string,
	change func(inventorydomain.Stock) (inventorydomain.Stock, error),
) (inventorydomain.Item, error) {
	for {
		if err := ctx.Err(); err != nil {
			return inventorydomain.Item{}, err
		}
		current, err := i.FindItemByID(ctx, identifier)
		if err != nil {
			return inventorydomain.Item{}, err
		}
		stock, err := inventorydomain.RestoreStock(current)
		if err != nil {
			stock = inventorydomain.RestoreLegacyStock(current)
		}
		updated, err := change(stock)
		if err != nil {
			return inventorydomain.Item{}, err
		}
		next := updated.Snapshot()
		var saved inventorydomain.Item
		err = sqlscan.Get(ctx, i.database, &saved,
			`UPDATE inventory_items SET quantity = ?, level = ?, updated_at = ?
			WHERE id = ? AND tracking_mode = ? AND quantity = ? AND level = ?
			RETURNING `+inventoryItemColumns,
			next.Quantity, next.Level, time.Now(), identifier, current.TrackingMode, current.Quantity, current.Level)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return inventorydomain.Item{}, fmt.Errorf("changing inventory stock: %w", err)
		}
		return saved, nil
	}
}
