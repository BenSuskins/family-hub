package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/bensuskins/family-hub/internal/application/shopping"
	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
)

type shoppingInventory struct{ transaction *sql.Tx }

func NewShoppingInventory(transaction *sql.Tx) shopping.Inventory {
	return &shoppingInventory{transaction: transaction}
}

func (s *shoppingInventory) TrackingMode(ctx context.Context, id string) (string, error) {
	var mode string
	if err := s.transaction.QueryRowContext(ctx, "SELECT tracking_mode FROM inventory_items WHERE id=?", id).
		Scan(&mode); err != nil {
		return "", shoppingError(err)
	}
	return mode, nil
}

func (s *shoppingInventory) ApplyRestock(
	ctx context.Context,
	identifier, mode string,
	quantity, level *int,
	updatedAt time.Time,
) error {
	if mode == inventorydomain.TrackingModeCount {
		_, err := s.transaction.ExecContext(
			ctx,
			"UPDATE inventory_items SET quantity=quantity+?,updated_at=? WHERE id=?",
			*quantity,
			updatedAt,
			identifier,
		)
		return err
	}
	_, err := s.transaction.ExecContext(
		ctx,
		"UPDATE inventory_items SET level=?,updated_at=? WHERE id=?",
		*level,
		updatedAt,
		identifier,
	)
	return err
}
