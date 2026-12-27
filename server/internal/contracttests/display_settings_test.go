package contracttests

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/displays"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type displaySettingsFake struct{ item *app.Display }

func (f *displaySettingsFake) List(context.Context) ([]app.Display, error) {
	if f.item == nil {
		return []app.Display{}, nil
	}
	return []app.Display{*f.item}, nil
}

func (f *displaySettingsFake) FindByID(_ context.Context, id string) (app.Display, error) {
	if f.item == nil || f.item.ID != id {
		return app.Display{}, app.ErrDisplayNotFound
	}
	return *f.item, nil
}

func (f *displaySettingsFake) FindByTokenID(ctx context.Context, _ string) (app.Display, error) {
	return f.FindByID(ctx, "display")
}

func (f *displaySettingsFake) UpdateSections(_ context.Context, id string, sections []string) error {
	if f.item == nil || f.item.ID != id {
		return app.ErrDisplayNotFound
	}
	f.item.EnabledSections = sections
	return nil
}

func (f *displaySettingsFake) UpdateDetails(_ context.Context, id, name string) error {
	if f.item == nil || f.item.ID != id {
		return app.ErrDisplayNotFound
	}
	f.item.Name = name
	return nil
}

func (f *displaySettingsFake) UpdateCommutePreferences(_ context.Context, id string, p app.CommutePreferences) error {
	if f.item == nil || f.item.ID != id {
		return app.ErrDisplayNotFound
	}
	f.item.CommutePreferences = p
	return nil
}

func (f *displaySettingsFake) Revoke(_ context.Context, id string) error {
	if f.item == nil || f.item.ID != id {
		return app.ErrDisplayNotFound
	}
	f.item = nil
	return nil
}

func TestDisplaySettingsStoreContract(t *testing.T) {
	factories := map[string]func(*testing.T) app.SettingsStore{
		"fake": func(*testing.T) app.SettingsStore {
			return &displaySettingsFake{item: &app.Display{ID: "display", Name: "Kitchen"}}
		},
		"sqlite": func(t *testing.T) app.SettingsStore {
			database := testutil.NewTestDatabase(t)
			ctx := context.Background()
			user, err := repository.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "display-settings", Email: "display-settings@example.com", Name: "Admin", Role: userapp.RoleAdmin})
			assert.NoError(t, err)
			store := repository.NewDisplayPairingRepository(database)
			assert.NoError(t, store.CreateChallenge(ctx, "display", "hash", time.Now().Add(5*time.Minute)))
			assert.NoError(t, store.ApproveChallenge(ctx, "display", "hash", "Kitchen", user.ID))
			assert.NoError(t, store.ClaimChallenge(ctx, "display", "hash", "display-token"))
			return store
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			service := app.NewSettings(factory(t))
			ctx := context.Background()
			assert.NoError(t, service.UpdateSections(ctx, "display", []string{"calendar", "weather"}))
			assert.NoError(t, service.UpdateDetails(ctx, "display", "Hall"))
			p := app.CommutePreferences{ToWork: app.CommuteSchedule{Weekdays: []int{2, 3}, Start: "06:30", End: "09:30"}, TrainCount: 3}
			p.HomeStationCode = "KEL"
			assert.NoError(t, service.UpdateCommutePreferences(ctx, "display", p))
			item, err := service.FindByID(ctx, "display")
			if err != nil || item.Name != "Hall" || len(item.EnabledSections) != 2 || item.CommutePreferences.HomeStationCode != "KEL" {
				t.Fatalf("display=%+v err=%v", item, err)
			}
			assert.NoError(t, service.Revoke(ctx, "display"))
			if _, err := service.FindByID(ctx, "display"); !errors.Is(err, app.ErrDisplayNotFound) {
				t.Fatalf("missing error=%v", err)
			}
		})
	}
}
