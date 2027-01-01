package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	"github.com/bensuskins/family-hub/internal/cleanup"
	shoppingdomain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/georgysavva/scany/v2/sqlscan"
)

type ShoppingRepository struct {
	database  *sql.DB
	inventory func(*sql.Tx) shoppingapp.Inventory
}

func NewShoppingRepository(database *sql.DB, inventory func(*sql.Tx) shoppingapp.Inventory) *ShoppingRepository {
	return &ShoppingRepository{database: database, inventory: inventory}
}

const shoppingColumns = "id,name,inventory_item_id,purchased,purchase_id,restocked,version"

func (s *ShoppingRepository) FindAll(ctx context.Context) ([]shoppingdomain.Item, error) {
	items := []shoppingdomain.Item{}
	err := sqlscan.Select(
		ctx,
		s.database,
		&items,
		"SELECT "+shoppingColumns+" FROM shopping_items ORDER BY purchased,created_at,id",
	)
	return items, err
}

func (s *ShoppingRepository) Delete(ctx context.Context, id string) error {
	result, err := s.database.ExecContext(ctx, "DELETE FROM shopping_items WHERE id=?", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return shoppingdomain.ErrNotFound
	}
	return nil
}

func (s *ShoppingRepository) ClearPurchased(ctx context.Context) error {
	_, err := s.database.ExecContext(ctx, "DELETE FROM shopping_items WHERE purchased=1")
	return err
}

func (s *ShoppingRepository) Transact(
	ctx context.Context,
	operation func(shoppingapp.Transaction) (bool, error),
) error {
	transaction, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(transaction)
	commit, err := operation(&shoppingTransaction{transaction: transaction, inventory: s.inventory(transaction)})
	if err != nil {
		return err
	}
	if !commit {
		return nil
	}
	return transaction.Commit()
}

type shoppingTransaction struct {
	transaction *sql.Tx
	inventory   shoppingapp.Inventory
}

func (s *shoppingTransaction) Inventory() shoppingapp.Inventory {
	return s.inventory
}

func (s *shoppingTransaction) Find(ctx context.Context, id string) (shoppingdomain.Aggregate, error) {
	item, err := s.item(ctx, id)
	if err != nil {
		return shoppingdomain.RestoreLegacy(item), shoppingError(err)
	}
	aggregate, restoreErr := shoppingdomain.Restore(item)
	if restoreErr != nil {
		aggregate = shoppingdomain.RestoreLegacy(item)
	}
	return aggregate, nil
}

func (s *shoppingTransaction) item(ctx context.Context, id string) (shoppingdomain.Item, error) {
	var item shoppingdomain.Item
	err := sqlscan.Get(ctx, s.transaction, &item, "SELECT "+shoppingColumns+" FROM shopping_items WHERE id=?", id)
	return item, err
}

func (s *shoppingTransaction) FindActive(
	ctx context.Context,
	inventoryItemID string,
) (shoppingdomain.Item, bool, error) {
	var item shoppingdomain.Item
	err := sqlscan.Get(
		ctx,
		s.transaction,
		&item,
		"SELECT "+shoppingColumns+" FROM shopping_items WHERE inventory_item_id=? AND purchased=0",
		inventoryItemID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return shoppingdomain.Item{}, false, nil
	}
	return item, err == nil, err
}

func (s *shoppingTransaction) Insert(ctx context.Context, item shoppingdomain.Item) (shoppingdomain.Item, error) {
	_, err := s.transaction.ExecContext(
		ctx,
		"INSERT INTO shopping_items(id,name,inventory_item_id) VALUES(?,?,?)",
		item.ID,
		item.Name,
		item.InventoryItemID,
	)
	if err != nil {
		return shoppingdomain.Item{}, shoppingError(err)
	}
	return s.item(ctx, item.ID)
}

func (s *shoppingTransaction) InsertPurchase(ctx context.Context, purchaseID, itemID string) error {
	_, err := s.transaction.ExecContext(
		ctx,
		"INSERT INTO shopping_purchases(id,shopping_item_id) VALUES(?,?)",
		purchaseID,
		itemID,
	)
	return err
}

func (s *shoppingTransaction) Save(ctx context.Context, item shoppingdomain.Item) error {
	result, err := s.transaction.ExecContext(
		ctx,
		"UPDATE shopping_items SET name=?,purchased=?,purchase_id=?,restocked=?,version=version+1 WHERE id=? AND version=?",
		item.Name,
		item.Purchased,
		item.PurchaseID,
		item.Restocked,
		item.ID,
		item.Version,
	)
	if err != nil {
		return shoppingError(err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return shoppingdomain.ErrConflict
	}
	return nil
}

func (s *shoppingTransaction) Claim(ctx context.Context, purchaseID string, at time.Time) (bool, error) {
	result, err := s.transaction.ExecContext(
		ctx,
		"UPDATE shopping_purchases SET restocked_at=? WHERE id=? AND restocked_at IS NULL",
		at,
		purchaseID,
	)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (s *shoppingTransaction) MarkRestocked(ctx context.Context, id string) error {
	_, err := s.transaction.ExecContext(ctx, "UPDATE shopping_items SET restocked=1,version=version+1 WHERE id=?", id)
	return err
}

func shoppingError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return shoppingdomain.ErrNotFound
	}
	if err != nil && (strings.Contains(err.Error(), "UNIQUE constraint") || strings.Contains(err.Error(), "locked")) {
		return shoppingdomain.ErrConflict
	}
	return err
}
