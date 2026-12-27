package inventory_test

import (
	"context"
	"errors"
	"testing"

	app "github.com/bensuskins/family-hub/internal/application/inventory"
	domain "github.com/bensuskins/family-hub/internal/domain/inventory"
)

type inventoryFake struct {
	area                  domain.Area
	readError, writeError error
}

func (i *inventoryFake) FindAllAreas(context.Context) ([]domain.Area, error) {
	return []domain.Area{i.area}, nil
}

func (i *inventoryFake) FindAreaByID(context.Context, string) (domain.Area, error) {
	return i.area, i.readError
}

func (i *inventoryFake) CreateArea(context.Context, domain.Area) (domain.Area, error) {
	return domain.Area{}, nil
}

func (i *inventoryFake) UpdateArea(_ context.Context, area domain.Area) error {
	i.area = area
	return i.writeError
}
func (i *inventoryFake) DeleteArea(context.Context, string) error { return nil }
func (i *inventoryFake) FindItemByID(context.Context, string) (domain.Item, error) {
	return domain.Item{}, nil
}

func (i *inventoryFake) CreateItem(context.Context, domain.Item) (domain.Item, error) {
	return domain.Item{}, nil
}
func (i *inventoryFake) UpdateItem(context.Context, domain.Item) error { return nil }
func (i *inventoryFake) DeleteItem(context.Context, string) error      { return nil }
func TestAreaUpdatePreservesFallbackAndCopies(t *testing.T) {
	store := &inventoryFake{area: domain.Area{ID: "pantry", Items: []domain.Item{{Name: "Milk"}}}}
	service := app.New(store)
	areas, err := service.FindAllAreas(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	areas[0].Items[0].Name = "Changed"
	if store.area.Items[0].Name != "Milk" {
		t.Fatal("snapshot changed storage")
	}
	store.readError = errors.New("read failed")
	saved, err := service.SaveArea(context.Background(), domain.Area{ID: "pantry", Name: "Pantry"})
	if err != nil || saved.Name != "Pantry" {
		t.Fatalf("fallback %+v: %v", saved, err)
	}
}
