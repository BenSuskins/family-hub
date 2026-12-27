package calendar

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrNotFound    = errors.New("calendar not found")
	ErrReadCreated = errors.New("failed to read created calendar")
	ErrWrite       = errors.New("failed to write calendar")
)

type SubscriptionStore interface {
	FindAll(context.Context) ([]Subscription, error)
	FindByID(context.Context, string) (Subscription, error)
	Create(context.Context, Subscription) error
	UpdateColor(context.Context, string, string) error
	Delete(context.Context, string) error
}
type Refresher interface {
	ForceRefreshByID(context.Context, string) error
}
type Subscriptions struct {
	store     SubscriptionStore
	refresher Refresher
	newID     func() string
}

func NewSubscriptions(store SubscriptionStore, refresher Refresher, newID func() string) *Subscriptions {
	return &Subscriptions{store: store, refresher: refresher, newID: newID}
}

func (s *Subscriptions) List(ctx context.Context) ([]Subscription, error) {
	items, err := s.store.FindAll(ctx)
	if items != nil {
		copied := make([]Subscription, len(items))
		for i, item := range items {
			copied[i] = copySubscription(item)
		}
		items = copied
	}
	return items, err
}

func (s *Subscriptions) Create(ctx context.Context, name, url, color string) (Subscription, error) {
	item := Subscription{ID: s.newID(), Name: name, URL: url, Color: color}
	if err := s.store.Create(ctx, item); err != nil {
		return Subscription{}, fmt.Errorf("%w: %w", ErrWrite, err)
	}
	result, err := s.store.FindByID(ctx, item.ID)
	if err != nil {
		return Subscription{}, fmt.Errorf("%w: %w", ErrReadCreated, err)
	}
	return copySubscription(result), nil
}

func (s *Subscriptions) UpdateColor(ctx context.Context, id, color string) (Subscription, error) {
	item, err := s.store.FindByID(ctx, id)
	if err != nil {
		return Subscription{}, err
	}
	if err = s.store.UpdateColor(ctx, item.ID, color); err != nil {
		return Subscription{}, fmt.Errorf("%w: %w", ErrWrite, err)
	}
	item.Color = color
	return copySubscription(item), nil
}

func (s *Subscriptions) Delete(ctx context.Context, id string) error {
	if _, err := s.store.FindByID(ctx, id); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, id); err != nil {
		return fmt.Errorf("%w: %w", ErrWrite, err)
	}
	return nil
}

func (s *Subscriptions) Refresh(ctx context.Context, id string) error {
	return s.refresher.ForceRefreshByID(ctx, id)
}

func copySubscription(item Subscription) Subscription {
	if item.CachedData != nil {
		value := *item.CachedData
		item.CachedData = &value
	}
	if item.LastFetchedAt != nil {
		value := *item.LastFetchedAt
		item.LastFetchedAt = &value
	}
	return item
}
