package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	SettingsKeyFamilyName    = "family_name"
	SettingsKeyMealWeekStart = "meal_week_start"
)

type SettingsRepository struct {
	database *sql.DB
}

func NewSettingsRepository(database *sql.DB) *SettingsRepository {
	return &SettingsRepository{database: database}
}

func (s *SettingsRepository) Get(ctx context.Context, key string) (string, error) {
	var value string
	err := s.database.QueryRowContext(ctx,
		"SELECT value FROM settings WHERE key = ?", key,
	).Scan(&value)
	if err != nil {
		return "", fmt.Errorf("getting setting %s: %w", key, err)
	}
	return value, nil
}

func (s *SettingsRepository) Set(ctx context.Context, key string, value string) error {
	_, err := s.database.ExecContext(ctx,
		"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = ?",
		key, value, value,
	)
	if err != nil {
		return fmt.Errorf("setting %s: %w", key, err)
	}
	return nil
}

func (s *SettingsRepository) Load(ctx context.Context, key string) (string, bool, error) {
	value, err := s.Get(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}
