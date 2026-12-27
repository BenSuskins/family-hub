package contracttests

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type userStoreFake struct{ items map[string]app.User }

func cloneContractUser(item app.User) app.User {
	if item.OnboardedAt != nil {
		value := *item.OnboardedAt
		item.OnboardedAt = &value
	}
	return item
}

func (fake *userStoreFake) List(ctx context.Context) ([]app.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var items []app.User
	for _, item := range fake.items {
		items = append(items, cloneContractUser(item))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name == items[j].Name {
			return items[i].ID < items[j].ID
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

func (fake *userStoreFake) Find(ctx context.Context, id string) (app.User, error) {
	if err := ctx.Err(); err != nil {
		return app.User{}, err
	}
	item, ok := fake.items[id]
	if !ok {
		return app.User{}, app.ErrNotFound
	}
	return cloneContractUser(item), nil
}

func (fake *userStoreFake) SetRole(ctx context.Context, identifier string, role app.Role) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if item, ok := fake.items[identifier]; ok {
		item.Role = role
		item.UpdatedAt = time.Now()
		fake.items[identifier] = item
	}
	return nil
}

func (fake *userStoreFake) SetAvatar(ctx context.Context, identifier, data string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if item, ok := fake.items[identifier]; ok {
		item.AvatarURL = "/avatar/" + identifier
		item.UpdatedAt = time.Now()
		fake.items[identifier] = item
	}
	return nil
}

func (fake *userStoreFake) ClearAvatar(ctx context.Context, identifier string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if item, ok := fake.items[identifier]; ok {
		item.AvatarURL = ""
		item.UpdatedAt = time.Now()
		fake.items[identifier] = item
	}
	return nil
}

func TestUserStoreContract(t *testing.T) {
	for _, name := range []string{"fake", "sqlite"} {
		t.Run(name, func(t *testing.T) { checkUserStoreContract(t, name) })
	}
}

func checkUserStoreContract(t *testing.T, name string) {
	ctx := context.Background()
	store := userStoreFixture(t, name)
	list, err := store.List(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "second" || list[1].ID != "first" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if list[1].OnboardedAt == nil {
		t.Fatal("onboarding timestamp missing")
	}
	*list[1].OnboardedAt = time.Time{}
	found, err := store.Find(ctx, "first")
	if err != nil || found.ID != "first" || found.OnboardedAt == nil || found.OnboardedAt.IsZero() {
		t.Fatalf("find = %+v, %v", found, err)
	}
	if _, err := store.Find(ctx, "missing"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("missing = %v", err)
	}
	checkUserUpdates(t, ctx, store)
}

func checkUserUpdates(t *testing.T, ctx context.Context, store app.Store) {
	assert.NoError(t, store.SetRole(ctx, "first", app.RoleAdmin))
	found, err := store.Find(ctx, "first")
	if err != nil || found.Role != app.RoleAdmin {
		t.Fatalf("role = %+v, %v", found, err)
	}
	assert.NoError(t, store.SetAvatar(ctx, "first", "data:image/png;base64,AAAA"))
	found, err = store.Find(ctx, "first")
	if err != nil || found.AvatarURL != "/avatar/first" {
		t.Fatalf("avatar = %+v, %v", found, err)
	}
	assert.NoError(t, store.ClearAvatar(ctx, "first"))
	found, err = store.Find(ctx, "first")
	if err != nil || found.AvatarURL != "" {
		t.Fatalf("cleared avatar = %+v, %v", found, err)
	}
	assert.NoError(t, store.SetRole(ctx, "missing", app.RoleAdmin), "missing role")
	assert.NoError(t, store.SetAvatar(ctx, "missing", "data"), "missing avatar")
	assert.NoError(t, store.ClearAvatar(ctx, "missing"), "missing clear")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Find(cancelled, "first"); err == nil {
		t.Fatal("cancelled lookup succeeded")
	}
	if err := store.SetRole(cancelled, "first", app.RoleMember); err == nil {
		t.Fatal("cancelled role update succeeded")
	}
}

func userStoreFixture(t *testing.T, name string) app.Store {
	t.Helper()
	ctx := context.Background()
	if name == "fake" {
		now := time.Now()
		return &userStoreFake{items: map[string]app.User{
			"first":  {ID: "first", OIDCSubject: "first-subject", Email: "first@example.com", Name: "Zebra", Role: app.RoleMember, CreatedAt: now, UpdatedAt: now, OnboardedAt: &now},
			"second": {ID: "second", OIDCSubject: "second-subject", Email: "second@example.com", Name: "Alpha", Role: app.RoleMember, CreatedAt: now, UpdatedAt: now},
		}}
	}
	database := testutil.NewTestDatabase(t)
	adapter := sqlite.NewUserRepository(database)
	for _, item := range []app.User{
		{ID: "first", OIDCSubject: "first-subject", Email: "first@example.com", Name: "Zebra", Role: app.RoleMember},
		{ID: "second", OIDCSubject: "second-subject", Email: "second@example.com", Name: "Alpha", Role: app.RoleMember},
	} {
		assert.Must(adapter.Create(ctx, item))(t)
	}
	assert.Must(database.ExecContext(ctx, "UPDATE users SET onboarded_at = ? WHERE id = ?", time.Now(), "first"))(t)
	return adapter
}
