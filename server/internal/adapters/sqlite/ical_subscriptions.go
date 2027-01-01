package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

type ICalSubscriptionRepository struct {
	database *sql.DB
}

func NewICalSubscriptionRepository(database *sql.DB) *ICalSubscriptionRepository {
	return &ICalSubscriptionRepository{database: database}
}

func (i *ICalSubscriptionRepository) FindAll(ctx context.Context) ([]calendarapp.Subscription, error) {
	var subs []calendarapp.Subscription
	err := sqlscan.Select(ctx, i.database, &subs,
		`SELECT id, name, url, color, cached_data, last_fetched_at, created_at
		FROM ical_subscriptions ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("querying ical subscriptions: %w", err)
	}
	return subs, nil
}

func (i *ICalSubscriptionRepository) FindByID(ctx context.Context, id string) (calendarapp.Subscription, error) {
	var sub calendarapp.Subscription
	err := sqlscan.Get(ctx, i.database, &sub,
		`SELECT id, name, url, color, cached_data, last_fetched_at, created_at
		FROM ical_subscriptions WHERE id = ?`, id,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return calendarapp.Subscription{}, calendarapp.ErrNotFound
	}
	if err != nil {
		return calendarapp.Subscription{}, fmt.Errorf("finding ical subscription by id: %w", err)
	}
	return sub, nil
}

func (i *ICalSubscriptionRepository) Create(ctx context.Context, sub calendarapp.Subscription) error {
	if sub.ID == "" {
		sub.ID = uuid.New().String()
	}
	if sub.Color == "" {
		sub.Color = "indigo"
	}
	_, err := i.database.ExecContext(ctx,
		`INSERT INTO ical_subscriptions (id, name, url, color, created_at) VALUES (?, ?, ?, ?, ?)`,
		sub.ID, sub.Name, sub.URL, sub.Color, time.Now(),
	)
	if err != nil {
		return fmt.Errorf("inserting ical subscription: %w", err)
	}
	return nil
}

func (i *ICalSubscriptionRepository) UpdateColor(ctx context.Context, id string, color string) error {
	_, err := i.database.ExecContext(ctx,
		`UPDATE ical_subscriptions SET color = ? WHERE id = ?`,
		color, id,
	)
	if err != nil {
		return fmt.Errorf("updating ical subscription color: %w", err)
	}
	return nil
}

func (i *ICalSubscriptionRepository) UpdateCache(
	ctx context.Context,
	identifier string,
	data string,
	fetchedAt time.Time,
) error {
	_, err := i.database.ExecContext(ctx,
		`UPDATE ical_subscriptions SET cached_data = ?, last_fetched_at = ? WHERE id = ?`,
		data, fetchedAt, identifier,
	)
	if err != nil {
		return fmt.Errorf("updating ical subscription cache: %w", err)
	}
	return nil
}

func (i *ICalSubscriptionRepository) Delete(ctx context.Context, id string) error {
	_, err := i.database.ExecContext(ctx,
		`DELETE FROM ical_subscriptions WHERE id = ?`, id,
	)
	if err != nil {
		return fmt.Errorf("deleting ical subscription: %w", err)
	}
	return nil
}
