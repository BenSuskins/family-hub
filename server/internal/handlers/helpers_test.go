package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/go-chi/chi/v5"
)

// apiFixture serves the API to a signed-in member, on an empty database.
type apiFixture struct {
	user       userapp.User
	router     *chi.Mux
	categories *repository.SQLiteCategoryRepository
	chores     *repository.SQLiteChoreRepository
	series     *repository.SQLiteChoreSeriesRepository
	inventory  *repository.SQLiteInventoryRepository
	meals      *repository.SQLiteMealPlanRepository
	recipes    *repository.SQLiteRecipeRepository
	settings   *repository.SQLiteSettingsRepository
}

func newAPIFixture(t *testing.T) apiFixture {
	t.Helper()
	database := testutil.NewTestDatabase(t)
	users := repository.NewUserRepository(database)
	fixture := apiFixture{
		user:       newTestUser(t, users),
		router:     chi.NewRouter(),
		categories: repository.NewCategoryRepository(database),
		chores:     repository.NewChoreRepository(database),
		series:     repository.NewChoreSeriesRepository(database),
		inventory:  repository.NewInventoryRepository(database),
		meals:      repository.NewMealPlanRepository(database),
		recipes:    repository.NewRecipeRepository(database),
		settings:   repository.NewSettingsRepository(database),
	}

	chores := choreapp.NewChoreService(fixture.chores, repository.NewChoreAssignmentRepository(database), users, fixture.series)
	meals := mealapp.New(fixture.meals)
	handler := &APIHandler{
		users:            userapp.New(users),
		categories:       categoryapp.New(fixture.categories),
		calendarView:     services.NewCalendarView(nil, chores, nil, meals, time.Now),
		choreService:     chores,
		mealService:      meals,
		recipes:          recipeapp.NewCatalogue(fixture.recipes, fixture.recipes, nil),
		inventoryService: inventoryapp.New(fixture.inventory),
		stockService:     inventoryapp.NewStockService(fixture.inventory),
		dashboard: dashboardapp.New(dashboardapp.Sources{
			Home:   householdapp.New(fixture.settings, fixture.settings),
			Bins:   services.NewDashboardBins(binsapp.New(services.NewBinScheduleAdapter(fixture.settings), services.BinCalendarParser{}, false, time.Now)),
			Chores: services.NewDashboardChores(chores),
			Meals:  services.NewDashboardMeals(meals),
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

func newTestUser(t *testing.T, users *repository.SQLiteUserRepository) userapp.User {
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
