package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/google/uuid"
)

type SQLiteICalSubscriptionRepository struct {
	database *sql.DB
}

func NewICalSubscriptionRepository(database *sql.DB) *SQLiteICalSubscriptionRepository {
	return &SQLiteICalSubscriptionRepository{database: database}
}

func (repository *SQLiteICalSubscriptionRepository) FindAll(ctx context.Context) ([]calendarapp.Subscription, error) {
	rows, err := repository.database.QueryContext(ctx,
		`SELECT id, name, url, color, cached_data, last_fetched_at, created_at
		FROM ical_subscriptions ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("querying ical subscriptions: %w", err)
	}
	defer cleanup.Close(rows)

	var subs []calendarapp.Subscription
	for rows.Next() {
		var sub calendarapp.Subscription
		if err := rows.Scan(&sub.ID, &sub.Name, &sub.URL, &sub.Color, &sub.CachedData, &sub.LastFetchedAt, &sub.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning ical subscription: %w", err)
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

func (repository *SQLiteICalSubscriptionRepository) FindByID(ctx context.Context, id string) (calendarapp.Subscription, error) {
	var sub calendarapp.Subscription
	err := repository.database.QueryRowContext(ctx,
		`SELECT id, name, url, color, cached_data, last_fetched_at, created_at
		FROM ical_subscriptions WHERE id = ?`, id,
	).Scan(&sub.ID, &sub.Name, &sub.URL, &sub.Color, &sub.CachedData, &sub.LastFetchedAt, &sub.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return calendarapp.Subscription{}, calendarapp.ErrNotFound
	}
	if err != nil {
		return calendarapp.Subscription{}, fmt.Errorf("finding ical subscription by id: %w", err)
	}
	return sub, nil
}

func (repository *SQLiteICalSubscriptionRepository) Create(ctx context.Context, sub calendarapp.Subscription) error {
	if sub.ID == "" {
		sub.ID = uuid.New().String()
	}
	if sub.Color == "" {
		sub.Color = "indigo"
	}
	_, err := repository.database.ExecContext(ctx,
		`INSERT INTO ical_subscriptions (id, name, url, color, created_at) VALUES (?, ?, ?, ?, ?)`,
		sub.ID, sub.Name, sub.URL, sub.Color, time.Now(),
	)
	if err != nil {
		return fmt.Errorf("inserting ical subscription: %w", err)
	}
	return nil
}

func (repository *SQLiteICalSubscriptionRepository) UpdateColor(ctx context.Context, id string, color string) error {
	_, err := repository.database.ExecContext(ctx,
		`UPDATE ical_subscriptions SET color = ? WHERE id = ?`,
		color, id,
	)
	if err != nil {
		return fmt.Errorf("updating ical subscription color: %w", err)
	}
	return nil
}

func (repository *SQLiteICalSubscriptionRepository) UpdateCache(ctx context.Context, id string, data string, fetchedAt time.Time) error {
	_, err := repository.database.ExecContext(ctx,
		`UPDATE ical_subscriptions SET cached_data = ?, last_fetched_at = ? WHERE id = ?`,
		data, fetchedAt, id,
	)
	if err != nil {
		return fmt.Errorf("updating ical subscription cache: %w", err)
	}
	return nil
}

func (repository *SQLiteICalSubscriptionRepository) Delete(ctx context.Context, id string) error {
	_, err := repository.database.ExecContext(ctx,
		`DELETE FROM ical_subscriptions WHERE id = ?`, id,
	)
	if err != nil {
		return fmt.Errorf("deleting ical subscription: %w", err)
	}
	return nil
}
