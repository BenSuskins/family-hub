package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/features"
	"github.com/bensuskins/family-hub/internal/adapters/ical"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/adapters/storedsettings"
	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// apiFixture serves the API to a signed-in member, on an empty database.
type apiFixture struct {
	user       userapp.User
	router     *chi.Mux
	categories *sqlite.SQLiteCategoryRepository
	chores     *sqlite.SQLiteChoreRepository
	series     *sqlite.SQLiteChoreSeriesRepository
	inventory  *sqlite.SQLiteInventoryRepository
	meals      *sqlite.SQLiteMealPlanRepository
	recipes    *sqlite.SQLiteRecipeRepository
	settings   *sqlite.SQLiteSettingsRepository
}

func newAPIFixture(t *testing.T) apiFixture {
	t.Helper()
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	fixture := apiFixture{
		user:       newTestUser(t, users),
		router:     chi.NewRouter(),
		categories: sqlite.NewCategoryRepository(database),
		chores:     sqlite.NewChoreRepository(database),
		series:     sqlite.NewChoreSeriesRepository(database),
		inventory:  sqlite.NewInventoryRepository(database),
		meals:      sqlite.NewMealPlanRepository(database),
		recipes:    sqlite.NewRecipeRepository(database),
		settings:   sqlite.NewSettingsRepository(database),
	}

	chores := choreapp.NewChoreService(choreapp.Dependencies{
		Chores: fixture.chores, Assignments: sqlite.NewChoreAssignmentRepository(database), Users: users, Series: fixture.series,
		ParseRecurrence: recurrence.Parse, NewID: uuid.NewString, Now: time.Now, Timezone: testutil.HouseholdTimezone,
	})
	meals := mealapp.New(fixture.meals)
	handler := &APIHandler{
		users:            userapp.New(users),
		categories:       categoryapp.New(fixture.categories),
		calendarView:     features.NewCalendarView(nil, chores, nil, meals, time.Now),
		choreService:     chores,
		mealService:      meals,
		recipes:          recipeapp.NewCatalogue(fixture.recipes, fixture.recipes, nil),
		inventoryService: inventoryapp.New(fixture.inventory),
		stockService:     inventoryapp.NewStockService(fixture.inventory),
		dashboard: dashboardapp.New(dashboardapp.Sources{
			Home:   householdapp.New(fixture.settings, fixture.settings),
			Bins:   features.NewDashboardBins(binsapp.New(storedsettings.NewBinScheduleAdapter(fixture.settings), ical.BinCalendarParser{}, false, time.Now)),
			Chores: features.NewDashboardChores(chores),
			Meals:  features.NewDashboardMeals(meals),
		}, time.Now),
	}

	router := fixture.router
	router.Use(signedInAs(fixture.user))
	router.Get("/api/dashboard", handler.DashboardStats)
	router.Get("/api/calendar", handler.ListCalendar)
	router.Post("/api/chores", handler.CreateChore)
	router.Post("/api/chores/{id}/complete", handler.CompleteChore)
	router.Get("/api/meals", handler.ListMeals)
	router.Get("/api/recipes", handler.ListRecipes)
	router.Post("/api/recipes", handler.CreateRecipe)
	router.Get("/api/recipes/{id}", handler.GetRecipe)
	router.Put("/api/recipes/{id}", handler.UpdateRecipe)
	router.Get("/api/inventory", handler.ListInventory)
	router.Post("/api/inventory/areas", handler.CreateInventoryArea)
	router.Delete("/api/inventory/areas/{id}", handler.DeleteInventoryArea)
	router.Post("/api/inventory/areas/{id}/items", handler.CreateInventoryItem)
	router.Put("/api/inventory/items/{id}", handler.UpdateInventoryItem)
	router.Patch("/api/inventory/items/{id}/stock", handler.UpdateInventoryStock)
	return fixture
}

// request stops the test when the response has a different status.
func (fixture apiFixture) request(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := doRequest(t, fixture.router, method, path, body)
	if response.Code != status {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
	return response
}

func newTestUser(t *testing.T, users *sqlite.SQLiteUserRepository) userapp.User {
	t.Helper()
	return assert.Must(users.Create(context.Background(), userapp.User{
		OIDCSubject: "subject", Email: "member@example.com", Name: "Member", Role: userapp.RoleMember,
	}))(t)
}

func signedInAs(user userapp.User) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), middleware.UserContextKey, user)))
		})
	}
}

func doRequest(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeResponse[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	assert.NoError(t, json.NewDecoder(response.Body).Decode(&body), "decoding response")
	return body
}
