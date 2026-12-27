package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/google/uuid"
)

type SQLiteAPITokenRepository struct {
	database *sql.DB
}

func NewAPITokenRepository(database *sql.DB) *SQLiteAPITokenRepository {
	return &SQLiteAPITokenRepository{database: database}
}

func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (repository *SQLiteAPITokenRepository) Create(ctx context.Context, token identityapp.TokenRecord) (identityapp.TokenRecord, error) {
	if token.ID == "" {
		token.ID = uuid.New().String()
	}
	token.CreatedAt = time.Now()

	_, err := repository.database.ExecContext(ctx,
		`INSERT INTO api_tokens (id, name, token_hash, scope, created_by_user_id, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		token.ID, token.Name, token.TokenHash, token.Scope, token.CreatedByUserID, token.ExpiresAt, token.CreatedAt,
	)
	if err != nil {
		return identityapp.TokenRecord{}, fmt.Errorf("creating api token: %w", err)
	}
	return token, nil
}

const tokenColumns = "id, name, token_hash, scope, COALESCE(created_by_user_id, ''), expires_at, created_at"

func (repository *SQLiteAPITokenRepository) FindByTokenHash(ctx context.Context, tokenHash string) (identityapp.TokenRecord, error) {
	var token identityapp.TokenRecord
	err := repository.database.QueryRowContext(ctx,
		"SELECT "+tokenColumns+" FROM api_tokens WHERE token_hash = ?", tokenHash,
	).Scan(tokenFields(&token)...)
	if err != nil {
		return identityapp.TokenRecord{}, fmt.Errorf("finding token by hash: %w", err)
	}
	return token, nil
}

func (repository *SQLiteAPITokenRepository) FindByUserIDAndName(ctx context.Context, userID string, name string) ([]identityapp.TokenRecord, error) {
	return repository.find(ctx, "WHERE created_by_user_id = ? AND name = ?", userID, name)
}

func (repository *SQLiteAPITokenRepository) FindAll(ctx context.Context) ([]identityapp.TokenRecord, error) {
	return repository.find(ctx, "")
}

func (repository *SQLiteAPITokenRepository) find(ctx context.Context, condition string, arguments ...any) ([]identityapp.TokenRecord, error) {
	rows, err := repository.database.QueryContext(ctx,
		"SELECT "+tokenColumns+" FROM api_tokens "+condition+" ORDER BY created_at DESC", arguments...,
	)
	if err != nil {
		return nil, fmt.Errorf("finding tokens: %w", err)
	}
	defer cleanup.Close(rows)

	var tokens []identityapp.TokenRecord
	for rows.Next() {
		var token identityapp.TokenRecord
		if err := rows.Scan(tokenFields(&token)...); err != nil {
			return nil, fmt.Errorf("scanning token: %w", err)
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

func tokenFields(token *identityapp.TokenRecord) []any {
	return []any{&token.ID, &token.Name, &token.TokenHash, &token.Scope, &token.CreatedByUserID, &token.ExpiresAt, &token.CreatedAt}
}

func (repository *SQLiteAPITokenRepository) Delete(ctx context.Context, id string) error {
	_, err := repository.database.ExecContext(ctx, "DELETE FROM api_tokens WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting token: %w", err)
	}
	return nil
}
