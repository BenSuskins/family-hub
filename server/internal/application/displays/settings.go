package displays

import (
	"context"
	"errors"
	"time"
)

var ErrDisplayNotFound = errors.New("display not found")

type Display struct {
	ID, Name, PairedByUserID string
	CreatedAt                time.Time
	EnabledSections          []string
	CommutePreferences       CommutePreferences
}
type SettingsStore interface {
	List(context.Context) ([]Display, error)
	FindByID(context.Context, string) (Display, error)
	FindByTokenID(context.Context, string) (Display, error)
	UpdateSections(context.Context, string, []string) error
	UpdateDetails(context.Context, string, string) error
	UpdateCommutePreferences(context.Context, string, CommutePreferences) error
	Revoke(context.Context, string) error
}
type Settings struct{ store SettingsStore }

func NewSettings(store SettingsStore) *Settings { return &Settings{store: store} }
func (s *Settings) List(ctx context.Context) ([]Display, error) {
	items, err := s.store.List(ctx)
	if items != nil {
		copied := make([]Display, len(items))
		for i, item := range items {
			copied[i] = copyDisplay(item)
		}
		items = copied
	}
	return items, err
}

func (s *Settings) FindByID(ctx context.Context, id string) (Display, error) {
	item, err := s.store.FindByID(ctx, id)
	return copyDisplay(item), err
}

func (s *Settings) FindByTokenID(ctx context.Context, id string) (Display, error) {
	item, err := s.store.FindByTokenID(ctx, id)
	return copyDisplay(item), err
}

func (s *Settings) UpdateSections(ctx context.Context, id string, sections []string) error {
	return s.store.UpdateSections(ctx, id, copyStrings(sections))
}

func (s *Settings) UpdateDetails(ctx context.Context, id, name string) error {
	return s.store.UpdateDetails(ctx, id, name)
}

func (s *Settings) UpdateCommutePreferences(ctx context.Context, id string, p CommutePreferences) error {
	return s.store.UpdateCommutePreferences(ctx, id, copyPreferences(p))
}

func (s *Settings) Revoke(ctx context.Context, id string) error {
	return s.store.Revoke(ctx, id)
}

func copyStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string{}, values...)
}

func copyPreferences(preferences CommutePreferences) CommutePreferences {
	if preferences.ToWork.Weekdays != nil {
		preferences.ToWork.Weekdays = append([]int{}, preferences.ToWork.Weekdays...)
	}
	if preferences.ToHome.Weekdays != nil {
		preferences.ToHome.Weekdays = append([]int{}, preferences.ToHome.Weekdays...)
	}
	return preferences
}

func copyDisplay(item Display) Display {
	item.EnabledSections = copyStrings(item.EnabledSections)
	item.CommutePreferences = copyPreferences(item.CommutePreferences)
	return item
}
