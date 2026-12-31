package sqlite

import (
	"context"
	"database/sql"

	"github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

// WidgetDeviceRepository keeps widget push tokens. Apple gives widgets their own
// tokens, and people can have widgets without allowing notifications.
type WidgetDeviceRepository struct{ database *sql.DB }

func NewWidgetDeviceRepository(database *sql.DB) *WidgetDeviceRepository {
	return &WidgetDeviceRepository{database: database}
}

// Register moves a device to the person who signed in on it last. That is safe,
// because a widget push carries no household data.
func (w *WidgetDeviceRepository) Register(ctx context.Context, device notifications.Device) error {
	_, err := w.database.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO widget_devices (id,user_id,token,environment,api_token_hash) VALUES (?,?,?,?,?)`,
		device.ID,
		device.UserID,
		device.Token,
		device.Environment,
		device.APITokenHash,
	)
	return err
}

func (w *WidgetDeviceRepository) Remove(ctx context.Context, identifier, userID string) error {
	_, err := w.database.ExecContext(
		ctx,
		`DELETE FROM widget_devices WHERE id = ? AND user_id = ?`,
		identifier,
		userID,
	)
	return err
}

// Devices leaves out devices whose API token has expired.
func (w *WidgetDeviceRepository) Devices(ctx context.Context) ([]notifications.Device, error) {
	rows, err := w.database.QueryContext(
		ctx,
		`SELECT d.id,d.user_id,d.token,d.environment FROM widget_devices d JOIN api_tokens t ON t.token_hash=d.api_token_hash WHERE t.expires_at IS NULL OR t.expires_at > CURRENT_TIMESTAMP ORDER BY d.id`,
	)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	devices := []notifications.Device{}
	for rows.Next() {
		var device notifications.Device
		if err := rows.Scan(&device.ID, &device.UserID, &device.Token, &device.Environment); err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}
	return devices, rows.Err()
}

func (w *WidgetDeviceRepository) Invalidate(ctx context.Context, device notifications.Device) error {
	_, err := w.database.ExecContext(
		ctx,
		`DELETE FROM widget_devices WHERE id=? AND token=? AND environment=?`,
		device.ID,
		device.Token,
		device.Environment,
	)
	return err
}
