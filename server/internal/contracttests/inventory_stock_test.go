package contracttests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/inventory"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	domain "github.com/bensuskins/family-hub/internal/domain/inventory"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type stockFake struct {
	mutex sync.Mutex
	item  domain.Item
}

func (s *stockFake) ModifyStock(ctx context.Context, identifier string, change func(domain.Stock) (domain.Stock, error)) (domain.Item, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Item{}, err
	}
	if identifier != s.item.ID {
		return domain.Item{}, domain.ErrItemNotFound
	}
	stock, err := domain.RestoreStock(s.item)
	if err != nil {
		stock = domain.RestoreLegacyStock(s.item)
	}
	updated, err := change(stock)
	if err != nil {
		return domain.Item{}, err
	}
	snapshot := updated.Snapshot()
	s.item.Quantity = snapshot.Quantity
	s.item.Level = snapshot.Level
	s.item.UpdatedAt = time.Now()
	return s.item, nil
}

func TestStockOperationContract(t *testing.T) {
	factories := map[string]func(*testing.T) (*app.StockService, string){
		"sqlite": func(t *testing.T) (*app.StockService, string) {
			database := testutil.NewTestDatabase(t)
			ctx := context.Background()
			user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "stock-contract", Email: "stock@example.com", Name: "Member", Role: userapp.RoleMember})
			assert.NoError(t, err)
			store := sqlite.NewInventoryRepository(database)
			area, err := store.CreateArea(ctx, domain.Area{Name: "Pantry", CreatedByUserID: user.ID})
			assert.NoError(t, err)
			item, err := store.CreateItem(ctx, domain.Item{AreaID: area.ID, Name: "Rice", TrackingMode: domain.TrackingModeCount, Quantity: 5, CreatedByUserID: user.ID})
			assert.NoError(t, err)
			return app.NewStockService(store), item.ID
		},
		"fake": func(t *testing.T) (*app.StockService, string) {
			return app.NewStockService(&stockFake{item: domain.Item{ID: "item", Name: "Rice", TrackingMode: domain.TrackingModeCount, Quantity: 5}}), "item"
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) { checkStockOperationContract(t, factory) })
	}
}

func checkStockOperationContract(t *testing.T, factory func(*testing.T) (*app.StockService, string)) {
	service, identifier := factory(t)
	ctx := context.Background()
	delta := int64(1)
	results := make(chan error, 20)
	start := make(chan struct{})
	for range 20 {
		go func() {
			<-start
			_, err := service.Update(ctx, identifier, domain.StockChange{QuantityDelta: &delta})
			results <- err
		}()
	}
	close(start)
	for range 20 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	zero := int64(0)
	saved, err := service.Update(ctx, identifier, domain.StockChange{QuantityDelta: &zero})
	if err != nil || saved.Quantity != 25 || saved.Name != "Rice" || saved.UpdatedAt.IsZero() {
		t.Fatalf("concurrent stock: %+v %v", saved, err)
	}
	decrease := int64(-100)
	saved, err = service.Update(ctx, identifier, domain.StockChange{QuantityDelta: &decrease})
	if err != nil || saved.Quantity != 0 {
		t.Fatalf("clamp: %+v %v", saved, err)
	}
	if _, err := service.Update(ctx, "missing", domain.StockChange{QuantityDelta: &delta}); !errors.Is(err, domain.ErrItemNotFound) {
		t.Fatalf("missing: %v", err)
	}
	level := int64(50)
	if _, err := service.Update(ctx, identifier, domain.StockChange{Level: &level}); !errors.Is(err, domain.ErrInvalidStockChange) {
		t.Fatalf("wrong mode: %v", err)
	}
}
