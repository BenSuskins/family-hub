package handlers

import (
	"net/http"
	"strings"
	"testing"

	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
)

func TestListInventory_EmptyIsNotNull(t *testing.T) {
	response := newAPIFixture(t).request(t, http.MethodGet, "/api/inventory", "", http.StatusOK)
	if strings.TrimSpace(response.Body.String()) != "[]" {
		t.Errorf("expected [] not null, got %s", response.Body.String())
	}
}

func TestInventory_FullFlow(t *testing.T) {
	api := newAPIFixture(t)
	api.request(t, http.MethodPost, "/api/inventory/areas", `{"name":""}`, http.StatusBadRequest)
	area := decodeResponse[inventorydomain.Area](t, api.request(t, http.MethodPost, "/api/inventory/areas",
		`{"name":"Bathroom","icon":"pills","tint":"teal"}`, http.StatusCreated))
	if area.ID == "" || area.Name != "Bathroom" || area.Icon != "pills" || area.Tint != "teal" {
		t.Fatalf("unexpected area: %+v", area)
	}

	itemsPath := "/api/inventory/areas/" + area.ID + "/items"
	item := decodeResponse[inventorydomain.Item](t, api.request(t, http.MethodPost, itemsPath,
		`{"name":"Toilet roll","quantity":12,"unit":"rolls","lowAt":8}`, http.StatusCreated))
	if item.AreaID != area.ID || item.TrackingMode != inventorydomain.TrackingModeCount || item.Quantity != 12 || item.LowAt != 8 {
		t.Fatalf("unexpected item: %+v", item)
	}
	areas := decodeResponse[[]inventorydomain.Area](t, api.request(t, http.MethodGet, "/api/inventory", "", http.StatusOK))
	if len(areas) != 1 || len(areas[0].Items) != 1 {
		t.Fatalf("expected 1 area with 1 item, got %+v", areas)
	}

	itemPath := "/api/inventory/items/" + item.ID
	updated := decodeResponse[inventorydomain.Item](t, api.request(t, http.MethodPut, itemPath,
		`{"name":"Toilet roll","quantity":3,"unit":"rolls","lowAt":8}`, http.StatusOK))
	if updated.Quantity != 3 {
		t.Errorf("expected quantity 3, got %d", updated.Quantity)
	}
	level := decodeResponse[inventorydomain.Item](t, api.request(t, http.MethodPost, itemsPath,
		`{"name":"Fabric softener","trackingMode":"level","level":40,"lowAt":20}`, http.StatusCreated))
	if level.TrackingMode != inventorydomain.TrackingModeLevel || level.Level != 40 || level.LowAt != 20 {
		t.Errorf("unexpected level item: %+v", level)
	}

	api.request(t, http.MethodDelete, "/api/inventory/areas/"+area.ID, "", http.StatusNoContent)
	api.request(t, http.MethodPut, itemPath, `{"name":"Toilet roll","quantity":1,"unit":"rolls","lowAt":8}`, http.StatusNotFound)
}
