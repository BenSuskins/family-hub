package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/cleanup"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

var defaultDisplaySections = []string{
	"calendar",
	"meals",
	"chores",
	"weather",
	"departures",
	"trains",
	"bins",
	"shopping",
	"inventory",
}

type DisplayPairingRepository struct{ database *sql.DB }

func NewDisplayPairingRepository(database *sql.DB) *DisplayPairingRepository {
	return &DisplayPairingRepository{database: database}
}

func (d *DisplayPairingRepository) CreateChallenge(
	ctx context.Context,
	identifier, secretHash string,
	expiresAt time.Time,
) error {
	_, err := d.database.ExecContext(
		ctx,
		`INSERT INTO display_pairing_challenges (id,secret_hash,expires_at) VALUES (?,?,?)`,
		identifier,
		secretHash,
		expiresAt,
	)
	if err != nil {
		return fmt.Errorf("creating display pairing challenge: %w", err)
	}
	return nil
}

func (d *DisplayPairingRepository) ApproveChallenge(
	ctx context.Context,
	identifier, secretHash, name, userID string,
) error {
	result, err := d.database.ExecContext(
		ctx,
		`UPDATE display_pairing_challenges SET status='approved',display_name=?,approved_by_user_id=? WHERE id=? AND secret_hash=? AND status='pending' AND expires_at>CURRENT_TIMESTAMP`,
		name,
		userID,
		identifier,
		secretHash,
	)
	if err != nil {
		return fmt.Errorf("approving display pairing challenge: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking display pairing approval: %w", err)
	}
	if count != 1 {
		return displayapp.ErrPairingUnavailable
	}
	return nil
}

func (d *DisplayPairingRepository) ClaimChallenge(
	ctx context.Context,
	identifier, secretHash string,
	tokenHash string,
) error {
	transaction, err := d.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning display claim: %w", err)
	}
	defer cleanup.Rollback(transaction)
	var name, userID string
	err = transaction.QueryRowContext(ctx, `SELECT display_name,approved_by_user_id FROM display_pairing_challenges WHERE id=? AND secret_hash=? AND status='approved' AND expires_at>CURRENT_TIMESTAMP`, identifier, secretHash).
		Scan(&name, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return displayapp.ErrPairingUnavailable
	}
	if err != nil {
		return fmt.Errorf("reading approved display challenge: %w", err)
	}
	tokenID := uuid.NewString()
	now := time.Now()
	if _, err = transaction.ExecContext(
		ctx,
		`INSERT INTO api_tokens (id,name,token_hash,scope,created_by_user_id,expires_at,created_at) VALUES (?,?,?,?,NULL,NULL,?)`,
		tokenID,
		"Wall display: "+name,
		tokenHash,
		identityapp.TokenScopeDisplay,
		now,
	); err != nil {
		return fmt.Errorf("creating display token: %w", err)
	}
	if err := insertDisplay(
		ctx,
		transaction,
		displayapp.Display{ID: identifier, Name: name, PairedByUserID: userID, CreatedAt: now},
		tokenID,
	); err != nil {
		return err
	}
	if _, err = transaction.ExecContext(
		ctx,
		`UPDATE display_pairing_challenges SET status='claimed',claimed_at=? WHERE id=? AND status='approved'`,
		now,
		identifier,
	); err != nil {
		return fmt.Errorf("completing display claim: %w", err)
	}
	if err = transaction.Commit(); err != nil {
		return fmt.Errorf("committing display claim: %w", err)
	}
	return nil
}

// insertDisplay saves a new display with the default sections and commute.
func insertDisplay(ctx context.Context, transaction *sql.Tx, display displayapp.Display, tokenID string) error {
	sections, err := json.Marshal(defaultDisplaySections)
	if err != nil {
		return fmt.Errorf("encoding display sections: %w", err)
	}
	commute, err := json.Marshal(defaultDisplayCommuteRecord())
	if err != nil {
		return fmt.Errorf("encoding display commute settings: %w", err)
	}
	if _, err = transaction.ExecContext(
		ctx,
		`INSERT INTO paired_displays (id,name,api_token_id,paired_by_user_id,created_at,enabled_sections,commute_preferences) VALUES (?,?,?,?,?,?,?)`,
		display.ID,
		display.Name,
		tokenID,
		display.PairedByUserID,
		display.CreatedAt,
		string(sections),
		string(commute),
	); err != nil {
		return fmt.Errorf("saving paired display: %w", err)
	}
	return nil
}

// displayRecord is a stored display, whose settings are JSON text.
type displayRecord struct {
	ID, Name, PairedByUserID string
	CreatedAt                time.Time
	EnabledSections          string
	CommutePreferences       string
}

func (d displayRecord) display() (displayapp.Display, error) {
	display := displayapp.Display{ID: d.ID, Name: d.Name, PairedByUserID: d.PairedByUserID, CreatedAt: d.CreatedAt}
	if err := json.Unmarshal([]byte(d.EnabledSections), &display.EnabledSections); err != nil {
		return displayapp.Display{}, fmt.Errorf("decoding paired display sections: %w", err)
	}
	preferences, err := decodeDisplayCommute(d.CommutePreferences)
	if err != nil {
		return displayapp.Display{}, fmt.Errorf("decoding paired display commute settings: %w", err)
	}
	display.CommutePreferences = preferences
	return display, nil
}

func (d *DisplayPairingRepository) List(ctx context.Context) ([]displayapp.Display, error) {
	var records []displayRecord
	if err := sqlscan.Select(
		ctx,
		d.database,
		&records,
		`SELECT id,name,COALESCE(paired_by_user_id,'') AS paired_by_user_id,created_at,enabled_sections,commute_preferences FROM paired_displays ORDER BY created_at DESC`,
	); err != nil {
		return nil, fmt.Errorf("listing paired displays: %w", err)
	}
	displays := make([]displayapp.Display, len(records))
	for index, record := range records {
		display, err := record.display()
		if err != nil {
			return nil, err
		}
		displays[index] = display
	}
	return displays, nil
}

func (d *DisplayPairingRepository) UpdateDetails(ctx context.Context, identifier, name string) error {
	result, err := d.database.ExecContext(ctx, `UPDATE paired_displays SET name=? WHERE id=?`, name, identifier)
	if err != nil {
		return fmt.Errorf("updating display name: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking display name update: %w", err)
	}
	if count == 0 {
		return displayapp.ErrDisplayNotFound
	}
	return nil
}

func (d *DisplayPairingRepository) UpdateCommutePreferences(
	ctx context.Context,
	identifier string,
	preferences displayapp.CommutePreferences,
) error {
	encoded, err := json.Marshal(commuteRecordFor(preferences))
	if err != nil {
		return fmt.Errorf("encoding display commute settings: %w", err)
	}
	result, err := d.database.ExecContext(
		ctx,
		`UPDATE paired_displays SET commute_preferences=? WHERE id=?`,
		string(encoded),
		identifier,
	)
	if err != nil {
		return fmt.Errorf("updating display commute settings: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking display commute update: %w", err)
	}
	if count == 0 {
		return displayapp.ErrDisplayNotFound
	}
	return nil
}

func (d *DisplayPairingRepository) UpdateSections(ctx context.Context, identifier string, sections []string) error {
	encoded, err := json.Marshal(sections)
	if err != nil {
		return fmt.Errorf("encoding display sections: %w", err)
	}
	result, err := d.database.ExecContext(
		ctx,
		`UPDATE paired_displays SET enabled_sections=? WHERE id=?`,
		string(encoded),
		identifier,
	)
	if err != nil {
		return fmt.Errorf("updating display sections: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking display update: %w", err)
	}
	if count == 0 {
		return displayapp.ErrDisplayNotFound
	}
	return nil
}

func (d *DisplayPairingRepository) FindByTokenID(ctx context.Context, tokenID string) (displayapp.Display, error) {
	return d.find(ctx, `WHERE api_token_id=?`, tokenID)
}

func (d *DisplayPairingRepository) FindByID(ctx context.Context, identifier string) (displayapp.Display, error) {
	return d.find(ctx, `WHERE id=?`, identifier)
}

func (d *DisplayPairingRepository) find(ctx context.Context, where string, value string) (displayapp.Display, error) {
	var display displayapp.Display
	var sections string
	var commute string
	err := d.database.QueryRowContext(ctx, `SELECT id,name,COALESCE(paired_by_user_id,''),created_at,enabled_sections,commute_preferences FROM paired_displays `+where, value).
		Scan(&display.ID, &display.Name, &display.PairedByUserID, &display.CreatedAt, &sections, &commute)
	if errors.Is(err, sql.ErrNoRows) {
		return displayapp.Display{}, displayapp.ErrDisplayNotFound
	}
	if err != nil {
		return displayapp.Display{}, err
	}
	if err := json.Unmarshal([]byte(sections), &display.EnabledSections); err != nil {
		return displayapp.Display{}, fmt.Errorf("decoding paired display sections: %w", err)
	}
	if preferences, err := decodeDisplayCommute(commute); err != nil {
		return displayapp.Display{}, fmt.Errorf("decoding paired display commute settings: %w", err)
	} else {
		display.CommutePreferences = preferences
	}
	return display, nil
}

func (d *DisplayPairingRepository) Revoke(ctx context.Context, identifier string) error {
	transaction, err := d.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning display revocation: %w", err)
	}
	defer cleanup.Rollback(transaction)
	var tokenID string
	if err := transaction.QueryRowContext(ctx, `SELECT api_token_id FROM paired_displays WHERE id=?`, identifier).
		Scan(&tokenID); errors.Is(
		err,
		sql.ErrNoRows,
	) {
		return displayapp.ErrDisplayNotFound
	} else if err != nil {
		return fmt.Errorf("finding display token: %w", err)
	}
	if _, err := transaction.ExecContext(ctx, `DELETE FROM api_tokens WHERE id=?`, tokenID); err != nil {
		return fmt.Errorf("revoking display token: %w", err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("committing display revocation: %w", err)
	}
	return nil
}
