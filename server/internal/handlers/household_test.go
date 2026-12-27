package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
	shoppingdomain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestHomeInfoAdminAndValidation(t *testing.T) {
	settings := repository.NewSettingsRepository(testutil.NewTestDatabase(t))
	handler := NewHouseholdHandler(householdapp.New(settings, settings), nil, nil, nil)
	for _, example := range []struct {
		role   userapp.Role
		body   string
		status int
	}{
		{userapp.RoleMember, `{"latitude":51.8,"longitude":0.7,"timezone":"Europe/London","arrivalMarginMinutes":10}`, 403},
		{userapp.RoleAdmin, `{"latitude":91,"longitude":0.7,"timezone":"Europe/London","arrivalMarginMinutes":10}`, 400},
		{userapp.RoleAdmin, `{"latitude":51.8,"longitude":0.7,"timezone":"invalid","arrivalMarginMinutes":10}`, 400},
		{userapp.RoleAdmin, `{"latitude":51.8,"longitude":0.7,"timezone":"Europe/London","arrivalMarginMinutes":121}`, 400},
		{userapp.RoleAdmin, `{"latitude":51.8,"longitude":0.7,"timezone":"Europe/London","arrivalMarginMinutes":10}`, 200},
	} {
		request := httptest.NewRequest(http.MethodPatch, "/api/home-info", strings.NewReader(example.body))
		request = request.WithContext(context.WithValue(request.Context(), middleware.UserContextKey, userapp.User{Role: example.role}))
		response := httptest.NewRecorder()
		handler.UpdateHomeInfo(response, request)
		if response.Code != example.status {
			t.Fatalf("%s: got %d: %s", example.body, response.Code, response.Body.String())
		}
	}
	response := httptest.NewRecorder()
	if err := settings.Set(context.Background(), repository.SettingsKeyFamilyName, "Willow"); err != nil {
		t.Fatal(err)
	}
	handler.HomeInfo(response, httptest.NewRequest(http.MethodGet, "/api/home-info", nil))
	var displaySettings struct {
		FamilyName string `json:"familyName"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &displaySettings); err != nil {
		t.Fatal(err)
	}
	if displaySettings.FamilyName != "Willow" {
		t.Fatalf("household name = %q", displaySettings.FamilyName)
	}
	var home homeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	if home.Latitude == nil || *home.Latitude != 51.8 || home.ArrivalMarginMinutes != 10 {
		t.Fatalf("unexpected home: %+v", home)
	}
}

func TestHomeInfoPartialUpdatePreservesStoredFields(t *testing.T) {
	settings := repository.NewSettingsRepository(testutil.NewTestDatabase(t))
	if err := settings.Set(context.Background(), "home_info", `{"latitude":51.8,"longitude":0.7,"timezone":"Europe/London","arrivalMarginMinutes":10}`); err != nil {
		t.Fatal(err)
	}
	handler := NewHouseholdHandler(householdapp.New(settings, settings), nil, nil, nil)
	request := httptest.NewRequest(http.MethodPatch, "/api/home-info", strings.NewReader(`{"arrivalMarginMinutes":20}`))
	request = request.WithContext(context.WithValue(request.Context(), middleware.UserContextKey, userapp.User{Role: userapp.RoleAdmin}))
	response := httptest.NewRecorder()
	handler.UpdateHomeInfo(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("partial update: %d: %s", response.Code, response.Body.String())
	}
	var home homeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	if home.Latitude == nil || *home.Latitude != 51.8 || home.Longitude == nil || *home.Longitude != 0.7 || home.Timezone != "Europe/London" || home.ArrivalMarginMinutes != 20 {
		t.Fatalf("partial update changed other fields: %+v", home)
	}
}

func TestShoppingPurchaseRestockAndDeletedInventory(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	database.SetMaxOpenConns(1)
	users := repository.NewUserRepository(database)
	user := newInventoryTestUser(t, users)
	inventory := repository.NewInventoryRepository(database)
	area, err := inventory.CreateArea(context.Background(), inventorydomain.Area{Name: "Kitchen", CreatedByUserID: user.ID})
	assert.NoError(t, err)
	stock, err := inventory.CreateItem(context.Background(), inventorydomain.Item{AreaID: area.ID, Name: "Soap", TrackingMode: "count", Quantity: 1, LowAt: 1, CreatedByUserID: user.ID})
	assert.NoError(t, err)
	handler := NewHouseholdHandler(householdapp.New(repository.NewSettingsRepository(database), repository.NewSettingsRepository(database)), nil, nil, shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, time.Now))
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), middleware.UserContextKey, user)))
		})
	})
	handler.RegisterShopping(router)
	call := func(method, path, body string, status int) shoppingResponse {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		if response.Code != status {
			t.Fatalf("%s %s: got %d: %s", method, path, response.Code, response.Body.String())
		}
		var item shoppingResponse
		if status == 200 || status == 201 {
			assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &item))
		}
		return item
	}
	body := fmt.Sprintf(`{"name":"Soap","inventoryItemID":%q}`, stock.ID)
	item := call("POST", "/api/shopping/items", body, 201)
	duplicate := call("POST", "/api/shopping/items", body, 201)
	if duplicate.ID != item.ID {
		t.Fatal("duplicate linked entry")
	}
	purchased := call("PATCH", "/api/shopping/items/"+item.ID, fmt.Sprintf(`{"purchased":true,"version":%d}`, item.Version), 200)
	call("PATCH", "/api/shopping/items/"+item.ID, `{"name":"stale edit","version":0}`, 409)
	restock := fmt.Sprintf(`{"purchaseID":%q,"quantity":3}`, *purchased.PurchaseID)
	call("POST", "/api/shopping/items/"+item.ID+"/restock", restock, 200)
	call("POST", "/api/shopping/items/"+item.ID+"/restock", restock, 200)
	updated, err := inventory.FindItemByID(context.Background(), stock.ID)
	if err != nil || updated.Quantity != 4 {
		t.Fatalf("stock must increase exactly once: %+v %v", updated, err)
	}
	assert.NoError(t, inventory.DeleteArea(context.Background(), area.ID))
	list, err := handler.shopping.List(context.Background())
	if err != nil || len(list) != 1 || list[0].InventoryItemID != nil {
		t.Fatalf("shopping item must survive inventory deletion: %+v %v", list, err)
	}
}

func TestConcurrentRestockChangesStockOnce(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := repository.NewUserRepository(database)
	user := newInventoryTestUser(t, users)
	inventory := repository.NewInventoryRepository(database)
	area, err := inventory.CreateArea(context.Background(), inventorydomain.Area{Name: "Bathroom", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	stock, err := inventory.CreateItem(context.Background(), inventorydomain.Item{AreaID: area.ID, Name: "Soap", TrackingMode: "count", Quantity: 2, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	shopping := shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, time.Now)
	item, err := shopping.Create(context.Background(), "Soap", &stock.ID)
	if err != nil {
		t.Fatal(err)
	}
	purchased := true
	item, err = shopping.Update(context.Background(), item.ID, shoppingdomain.Change{Purchased: &purchased, Version: item.Version})
	if err != nil {
		t.Fatal(err)
	}
	quantity := 4
	failures := make(chan error, 8)
	for index := 0; index < 8; index++ {
		go func() {
			_, err := shopping.Restock(context.Background(), item.ID, shoppingdomain.Restock{PurchaseID: *item.PurchaseID, Quantity: &quantity})
			failures <- err
		}()
	}
	for index := 0; index < 8; index++ {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	updated, err := inventory.FindItemByID(context.Background(), stock.ID)
	if err != nil || updated.Quantity != 6 {
		t.Fatalf("expected six units after concurrent requests: %+v %v", updated, err)
	}
}

func TestShoppingLevelRestockAndRestore(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	user := newInventoryTestUser(t, repository.NewUserRepository(database))
	inventory := repository.NewInventoryRepository(database)
	area, err := inventory.CreateArea(context.Background(), inventorydomain.Area{Name: "Laundry", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	stock, err := inventory.CreateItem(context.Background(), inventorydomain.Item{AreaID: area.ID, Name: "Detergent", TrackingMode: "level", Level: 10, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	shopping := shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, time.Now)
	item, err := shopping.Create(context.Background(), stock.Name, &stock.ID)
	if err != nil {
		t.Fatal(err)
	}
	purchased := true
	item, err = shopping.Update(context.Background(), item.ID, shoppingdomain.Change{Purchased: &purchased, Version: item.Version})
	if err != nil {
		t.Fatal(err)
	}
	quantity := 2
	if _, err := shopping.Restock(context.Background(), item.ID, shoppingdomain.Restock{PurchaseID: *item.PurchaseID, Quantity: &quantity}); !errors.Is(err, shoppingdomain.ErrInvalid) {
		t.Fatalf("level item accepted quantity: %v", err)
	}
	invalid := 101
	if _, err := shopping.Restock(context.Background(), item.ID, shoppingdomain.Restock{PurchaseID: *item.PurchaseID, Level: &invalid}); !errors.Is(err, shoppingdomain.ErrInvalid) {
		t.Fatalf("invalid percentage: %v", err)
	}
	level := 80
	request := shoppingdomain.Restock{PurchaseID: *item.PurchaseID, Level: &level}
	item, err = shopping.Restock(context.Background(), item.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	purchased = false
	item, err = shopping.Update(context.Background(), item.ID, shoppingdomain.Change{Purchased: &purchased, Version: item.Version})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shopping.Restock(context.Background(), item.ID, request); !errors.Is(err, shoppingdomain.ErrConflict) {
		t.Fatalf("old purchase accepted: %v", err)
	}
	updated, err := inventory.FindItemByID(context.Background(), stock.ID)
	if err != nil || updated.Level != 80 {
		t.Fatalf("restore reversed inventory: %+v %v", updated, err)
	}
}
