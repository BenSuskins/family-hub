package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestOpenAPIInventoryBoundaryContract(t *testing.T) {
	fixture := newContractFixture(t)
	request := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		httpRequest := httptest.NewRequest(method, path, strings.NewReader(body))
		httpRequest.RemoteAddr = "198.19.17.23:1234"
		if token != "" {
			httpRequest.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			httpRequest.Header.Set("Content-Type", "application/json")
		}
		out := httptest.NewRecorder()
		fixture.application.router.ServeHTTP(out, httpRequest)
		return out
	}
	for _, example := range []struct {
		path, token string
		status      int
	}{
		{"/api/inventory", "", 401}, {"/api/inventory", "display", 401}, {"/api/display/inventory", "member", 401},
	} {
		response := request(http.MethodGet, example.path, example.token, "")
		if response.Code != example.status {
			t.Fatalf("%s token %q: %d %s", example.path, example.token, response.Code, response.Body.String())
		}
	}
	empty := fixture.request(t, http.MethodGet, "/api/inventory", "member", "", true)
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("empty inventory: %d %s", empty.Code, empty.Body.String())
	}
	areaResponse := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/inventory/areas", "member", `{"name":"Pantry"}`, true)
	var area map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(areaResponse.Body.Bytes(), &area))
	assertFields(t, area, "ID", "Name", "Icon", "Tint", "Items", "CreatedByUserID", "CreatedAt", "UpdatedAt")
	if string(area["Items"]) != "[]" || string(area["Icon"]) != `"box"` || string(area["Tint"]) != `"blue"` {
		t.Fatalf("area defaults %s", areaResponse.Body.String())
	}
	var areaID string
	assert.NoError(t, json.Unmarshal(area["ID"], &areaID))
	checkInventoryItemBoundary(t, fixture, request, area, areaID)
}

func checkInventoryItemBoundary(t *testing.T, fixture *contractFixture, request func(method string, path string, token string, body string) *httptest.ResponseRecorder, area map[string]json.RawMessage, areaID string) {
	itemResponse := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/inventory/areas/"+areaID+"/items", "member", `{"name":"Milk","trackingMode":"count","quantity":3}`, true)
	var item map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(itemResponse.Body.Bytes(), &item))
	assertFields(t, item, "ID", "AreaID", "Name", "TrackingMode", "Quantity", "Level", "Unit", "LowAt", "CreatedByUserID", "CreatedAt", "UpdatedAt")
	var itemID string
	assert.NoError(t, json.Unmarshal(item["ID"], &itemID))
	display := fixture.request(t, http.MethodGet, "/api/display/inventory", "display", "", true)
	if display.Code != http.StatusOK || !strings.Contains(display.Body.String(), `"Name":"Milk"`) {
		t.Fatalf("display: %d %s", display.Code, display.Body.String())
	}
	for _, example := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPut, "/api/inventory/areas/missing", `{`, 404},
		{http.MethodPost, "/api/inventory/areas/missing/items", `{`, 404},
		{http.MethodPut, "/api/inventory/items/missing", `{`, 404},
		{http.MethodPatch, "/api/inventory/items/missing/stock", `{}`, 400},
		{http.MethodPatch, "/api/inventory/items/missing/stock", `{"quantity":1}`, 404},
		{http.MethodPatch, "/api/inventory/items/" + itemID + "/stock", `{"quantity":-1}`, 400},
	} {
		response := request(example.method, example.path, "member", example.body)
		if response.Code != example.status {
			t.Fatalf("%s %s: got %d want %d: %s", example.method, example.path, response.Code, example.status, response.Body.String())
		}
	}
	checkDisplayStock(t, fixture, area, areaID, item, itemID)
}

func checkDisplayStock(t *testing.T, fixture *contractFixture, area map[string]json.RawMessage, areaID string, item map[string]json.RawMessage, itemID string) {
	displayUpdate := fixture.expect(t, http.StatusOK, http.MethodPut, "/api/display/inventory/items/"+itemID+"/stock", "display", `{"quantityDelta":-2}`, true)
	assert.NoError(t, json.Unmarshal(displayUpdate.Body.Bytes(), &item))
	if string(item["Quantity"]) != "1" {
		t.Fatalf("display stock result: %s", displayUpdate.Body.String())
	}
	updated := fixture.expect(t, http.StatusOK, http.MethodPut, "/api/inventory/areas/"+areaID, "member", `{"name":"Renamed"}`, true)
	assert.NoError(t, json.Unmarshal(updated.Body.Bytes(), &area))
	if string(area["Icon"]) != `"box"` || string(area["Tint"]) != `"blue"` {
		t.Fatalf("empty icon/tint must preserve values: %s", updated.Body.String())
	}
}
