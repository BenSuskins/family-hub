package contracttests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type managedTokenFake struct {
	records []app.TokenRecord
	next    int
}

func (m *managedTokenFake) Create(_ context.Context, record app.TokenRecord) (app.TokenRecord, error) {
	for _, existing := range m.records {
		if existing.TokenHash == record.TokenHash || (record.ID != "" && existing.ID == record.ID) {
			return app.TokenRecord{}, errors.New("duplicate token")
		}
	}
	if record.ID == "" {
		m.next++
		record.ID = fmt.Sprint(m.next)
	}
	record.CreatedAt = time.Now()
	if record.ExpiresAt != nil {
		expiry := *record.ExpiresAt
		record.ExpiresAt = &expiry
	}
	m.records = append([]app.TokenRecord{record}, m.records...)
	return record, nil
}

func (m *managedTokenFake) FindAll(context.Context) ([]app.TokenRecord, error) {
	result := make([]app.TokenRecord, len(m.records))
	copy(result, m.records)
	for index, record := range result {
		if record.ExpiresAt != nil {
			expiry := *record.ExpiresAt
			result[index].ExpiresAt = &expiry
		}
	}
	return result, nil
}

func (m *managedTokenFake) Delete(_ context.Context, id string) error {
	for index, record := range m.records {
		if record.ID == id {
			m.records = append(m.records[:index], m.records[index+1:]...)
			break
		}
	}
	return nil
}

func TestTokenAdministrationStoreContract(t *testing.T) {
	factories := map[string]func(*testing.T) (app.TokenStore, string){
		"fake": func(*testing.T) (app.TokenStore, string) { return &managedTokenFake{}, "user" },
		"sqlite": func(t *testing.T) (app.TokenStore, string) {
			database := testutil.NewTestDatabase(t)
			user, err := sqlite.NewUserRepository(database).Create(context.Background(), userapp.User{OIDCSubject: "token-contract", Name: "Family", Role: userapp.RoleAdmin})
			assert.NoError(t, err)
			return sqlite.NewAPITokenRepository(database), user.ID
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) { checkTokenAdministrationStoreContract(t, factory) })
	}
}

func checkTokenAdministrationStoreContract(t *testing.T, factory func(*testing.T) (app.TokenStore, string)) {
	store, user := factory(t)
	ctx := context.Background()
	expiration := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	originalExpiration := expiration
	first, err := store.Create(ctx, app.TokenRecord{Name: "Tablet", TokenHash: "hash-1", Scope: "api", CreatedByUserID: user, ExpiresAt: &expiration})
	assert.NoError(t, err)
	expiration = expiration.Add(time.Hour)
	if first.ID == "" || first.CreatedAt.IsZero() {
		t.Fatalf("created=%+v", first)
	}
	_, err = store.Create(ctx, app.TokenRecord{Name: "Duplicate", TokenHash: "hash-1", Scope: "api", CreatedByUserID: user})
	if err == nil {
		t.Fatal("duplicate hash accepted")
	}
	second, err := store.Create(ctx, app.TokenRecord{Name: "Phone", TokenHash: "hash-2", Scope: "display", CreatedByUserID: user})
	assert.NoError(t, err)
	records, err := store.FindAll(ctx)
	if err != nil || len(records) != 2 {
		t.Fatalf("records=%+v err=%v", records, err)
	}
	found := map[string]app.TokenRecord{}
	for _, record := range records {
		found[record.ID] = record
	}
	if found[first.ID].ExpiresAt == nil || !found[first.ID].ExpiresAt.Equal(originalExpiration) {
		t.Fatalf("expiration=%v", found[first.ID].ExpiresAt)
	}
	*found[first.ID].ExpiresAt = expiration
	again, err := store.FindAll(ctx)
	assert.NoError(t, err)
	for _, token := range again {
		if token.ID == first.ID && !token.ExpiresAt.Equal(originalExpiration) {
			t.Fatalf("stored expiration changed: %v", token.ExpiresAt)
		}
	}
	if found[first.ID].TokenHash != "hash-1" || found[first.ID].CreatedByUserID != user || found[second.ID].Scope != "display" {
		t.Fatalf("records=%+v", records)
	}
	checkTokenDeletion(t, store, ctx, first, second)
}

func checkTokenDeletion(t *testing.T, store app.TokenStore, ctx context.Context, first app.TokenRecord, second app.TokenRecord) {
	assert.NoError(t, store.Delete(ctx, first.ID))
	assert.NoError(t, store.Delete(ctx, "unknown"))
	records, err := store.FindAll(ctx)
	if err != nil || len(records) != 1 || records[0].ID != second.ID {
		t.Fatalf("records=%+v err=%v", records, err)
	}
}
