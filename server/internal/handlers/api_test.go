package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/bins"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/go-chi/chi/v5"
)

func TestRequireUser_RejectsNonAPIScopedToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tokenRepo := repository.NewAPITokenRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + time.Now().String(),
		Email:       "scope-test@example.com",
		Name:        "Scope Test User",
		Role:        userapp.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	rawToken := "non-api-scoped-test-token"
	_, err = tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name:            "Stale Token",
		TokenHash:       repository.HashToken(rawToken),
		Scope:           "ical", // legacy value from before scope removal
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating stale-scope token: %v", err)
	}

	apiHandler := NewAPIHandler(nil, nil, nil, identityapp.NewTokenAdministration(tokenRepo, services.NewCredentialSecret, repository.HashToken), nil, nil, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Group(func(r chi.Router) {
		r.Use(middleware.RequireUser(tokenRepo, userRepo))
		r.Get("/api/chores", apiHandler.ListChores)
	})

	request := httptest.NewRequest(http.MethodGet, "/api/chores", nil)
	request.Header.Set("Authorization", "Bearer "+rawToken)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 for non-api-scoped token on API route, got %d", recorder.Code)
	}
}

func TestDeleteToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tokenRepo := repository.NewAPITokenRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + time.Now().String(),
		Email:       "test@example.com",
		Name:        "Test User",
		Role:        userapp.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	created, err := tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name:            "To Revoke",
		TokenHash:       "hash-revoke",
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating token: %v", err)
	}

	handler := NewAPIHandler(nil, nil, nil, identityapp.NewTokenAdministration(tokenRepo, services.NewCredentialSecret, repository.HashToken), nil, nil, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Delete("/api/tokens/{id}", handler.DeleteToken)

	request := httptest.NewRequest(http.MethodDelete, "/api/tokens/"+created.ID, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	tokens, err := tokenRepo.FindAll(ctx)
	if err != nil {
		t.Fatalf("listing tokens after delete: %v", err)
	}
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens after revoke, got %d", len(tokens))
	}
}

func TestCompleteChore_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-complete",
		Email:       "complete@example.com",
		Name:        "Complete User",
		Role:        userapp.RoleMember,
	}))(t)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Chore to complete",
		CreatedByUserID: user.ID,
		Status:          choredomain.StatusPending,
	}))(t)

	choreService := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, repository.NewChoreSeriesRepository(database))
	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil, choreService, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
			ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
			next.ServeHTTP(writer, httpRequest.WithContext(ctx))
		})
	})
	router.Post("/api/chores/{id}/complete", handler.CompleteChore)

	request := httptest.NewRequest(http.MethodPost, "/api/chores/"+chore.ID+"/complete", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", recorder.Code, recorder.Body.String())
	}

	updated := assert.Must(choreRepo.FindByID(ctx, chore.ID))(t)
	if updated.Status != choredomain.StatusCompleted {
		t.Errorf("expected chore to be completed, got %s", updated.Status)
	}
}

func TestCompleteChore_API_NotFound(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-notfound",
		Email:       "notfound@example.com",
		Name:        "Not Found User",
		Role:        userapp.RoleMember,
	}))(t)

	choreService := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, repository.NewChoreSeriesRepository(database))
	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil, choreService, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
			ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
			next.ServeHTTP(writer, httpRequest.WithContext(ctx))
		})
	})
	router.Post("/api/chores/{id}/complete", handler.CompleteChore)

	request := httptest.NewRequest(http.MethodPost, "/api/chores/nonexistent-id/complete", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCompleteChore_API_AlreadyComplete(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-alreadycomplete",
		Email:       "alreadycomplete@example.com",
		Name:        "Already Complete User",
		Role:        userapp.RoleMember,
	}))(t)

	chore := assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Already completed chore",
		CreatedByUserID: user.ID,
		Status:          choredomain.StatusCompleted,
	}))(t)

	choreService := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, repository.NewChoreSeriesRepository(database))
	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil, choreService, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
			ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
			next.ServeHTTP(writer, httpRequest.WithContext(ctx))
		})
	})
	router.Post("/api/chores/{id}/complete", handler.CompleteChore)

	request := httptest.NewRequest(http.MethodPost, "/api/chores/"+chore.ID+"/complete", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestListMeals_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	mealPlanRepo := repository.NewMealPlanRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-meals",
		Email:       "meals@example.com",
		Name:        "Meals User",
		Role:        userapp.RoleMember,
	}))(t)

	assert.NoError(t, mealPlanRepo.Upsert(ctx, mealapp.Meal{
		Date:            "2026-03-09",
		MealType:        mealapp.Dinner,
		Name:            "Pasta",
		CreatedByUserID: user.ID,
	}))

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, mealapp.New(mealPlanRepo), nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/meals", handler.ListMeals)

	request := httptest.NewRequest(http.MethodGet, "/api/meals?week=2026-03-09", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var meals []mealapp.Meal
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&meals))
	if len(meals) != 1 {
		t.Errorf("expected 1 meal, got %d", len(meals))
	}
}

func TestListMeals_API_UsesWeekParamAsStartDate(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	mealPlanRepo := repository.NewMealPlanRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-meals-start",
		Email:       "meals-start@example.com",
		Name:        "Meals Start User",
		Role:        userapp.RoleMember,
	}))(t)

	assert.NoError(t, mealPlanRepo.Upsert(ctx, mealapp.Meal{
		Date:            "2026-03-13",
		MealType:        mealapp.Dinner,
		Name:            "Friday Pasta",
		CreatedByUserID: user.ID,
	}))
	assert.NoError(t, mealPlanRepo.Upsert(ctx, mealapp.Meal{
		Date:            "2026-03-19",
		MealType:        mealapp.Dinner,
		Name:            "Thursday Pasta",
		CreatedByUserID: user.ID,
	}))
	assert.NoError(t, mealPlanRepo.Upsert(ctx, mealapp.Meal{
		Date:            "2026-03-20",
		MealType:        mealapp.Dinner,
		Name:            "Next Friday Pasta",
		CreatedByUserID: user.ID,
	}))

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, mealapp.New(mealPlanRepo), nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/meals", handler.ListMeals)

	request := httptest.NewRequest(http.MethodGet, "/api/meals?week=2026-03-13", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var meals []mealapp.Meal
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&meals))
	if len(meals) != 2 {
		t.Errorf("expected 2 meals (Fri 2026-03-13 through Thu 2026-03-19), got %d", len(meals))
	}
}

func TestListMeals_API_InvalidWeekParam(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	mealPlanRepo := repository.NewMealPlanRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, mealapp.New(mealPlanRepo), nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/meals", handler.ListMeals)

	request := httptest.NewRequest(http.MethodGet, "/api/meals?week=not-a-date", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", recorder.Code)
	}
}

func TestListMeals_API_DefaultsToCurrentWeek(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	mealPlanRepo := repository.NewMealPlanRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, mealapp.New(mealPlanRepo), nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/meals", handler.ListMeals)

	request := httptest.NewRequest(http.MethodGet, "/api/meals", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", recorder.Code)
	}
}

func TestListRecipes_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-recipes",
		Email:       "recipes@example.com",
		Name:        "Recipe User",
		Role:        userapp.RoleMember,
	}))(t)

	assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Pasta Bake",
		CreatedByUserID: user.ID,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/recipes", handler.ListRecipes)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var recipes []recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipes))
	if len(recipes) != 1 {
		t.Errorf("expected 1 recipe, got %d", len(recipes))
	}
}

func TestGetRecipe_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-recipe-detail",
		Email:       "detail@example.com",
		Name:        "Detail User",
		Role:        userapp.RoleMember,
	}))(t)

	created := assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Fish Pie",
		CreatedByUserID: user.ID,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/recipes/{id}", handler.GetRecipe)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes/"+created.ID, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var recipe recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if recipe.Title != "Fish Pie" {
		t.Errorf("expected title Fish Pie, got %s", recipe.Title)
	}
}

func getRecipeJSON(t *testing.T, seed recipeapp.SavedRecipe) recipeapp.SavedRecipe {
	t.Helper()

	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + seed.Title,
		Email:       "cook@example.com",
		Name:        "Cook",
		Role:        userapp.RoleMember,
	})
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}

	seed.CreatedByUserID = user.ID
	created, err := recipeRepo.Create(ctx, seed)
	if err != nil {
		t.Fatalf("creating recipe: %v", err)
	}

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")
	router := chi.NewRouter()
	router.Get("/api/recipes/{id}", handler.GetRecipe)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes/"+created.ID, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var recipe recipeapp.SavedRecipe
	if err := json.NewDecoder(recorder.Body).Decode(&recipe); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	return recipe
}

// Recipes predating the steps column keep their method in Instructions. The API
// splits that blob into steps so those recipes work on iPhone and Apple Watch.
func TestGetRecipe_API_FallsBackToInstructions(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title:        "Legacy Stew",
		Instructions: "Brown the beef\nAdd stock\nSimmer for 90 minutes",
	})

	want := []string{"Brown the beef", "Add stock", "Simmer for 90 minutes"}
	if len(recipe.Steps) != len(want) {
		t.Fatalf("got %d steps %q, want %d", len(recipe.Steps), recipe.Steps, len(want))
	}
	for i := range want {
		if recipe.Steps[i] != want[i] {
			t.Errorf("step %d = %q, want %q", i, recipe.Steps[i], want[i])
		}
	}
}

func TestGetRecipe_API_DoesNotOverrideRealSteps(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title:        "Modern Stew",
		Instructions: "ignore me\nand me",
		Steps:        []string{"Brown the beef"},
	})

	if len(recipe.Steps) != 1 || recipe.Steps[0] != "Brown the beef" {
		t.Errorf("got steps %q, want the stored steps to win", recipe.Steps)
	}
}

func TestGetRecipe_API_PopulatesStepDurations(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title: "Timed Pasta",
		Steps: []string{"Chop the garlic", "Boil for 11 minutes", "Serve"},
	})

	if len(recipe.StepDurations) != 3 {
		t.Fatalf("got %d durations, want 3 aligned with steps", len(recipe.StepDurations))
	}
	if recipe.StepDurations[0] != nil {
		t.Errorf("step 0 got a %d second timer, want none", *recipe.StepDurations[0])
	}
	if recipe.StepDurations[1] == nil || *recipe.StepDurations[1] != 660 {
		t.Errorf("step 1 got %v, want a 660 second timer", recipe.StepDurations[1])
	}
	if recipe.StepDurations[2] != nil {
		t.Errorf("step 2 got a %d second timer, want none", *recipe.StepDurations[2])
	}
}

func TestListRecipes_API_OmitsStepDurations(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-list-durations",
		Email:       "list@example.com",
		Name:        "List User",
		Role:        userapp.RoleMember,
	}))(t)
	assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Timed Pasta",
		Steps:           []string{"Boil for 11 minutes"},
		CreatedByUserID: user.ID,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")
	request := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	recorder := httptest.NewRecorder()
	handler.ListRecipes(recorder, request)

	var recipes []recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipes))
	if len(recipes) != 1 {
		t.Fatalf("got %d recipes, want 1", len(recipes))
	}
	// The list query omits steps, so there is nothing to align durations against.
	if recipes[0].StepDurations != nil {
		t.Errorf("got %v, want no durations on the list endpoint", recipes[0].StepDurations)
	}
}

func TestListRecipes_API_Empty(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/recipes", handler.ListRecipes)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	body := strings.TrimSpace(recorder.Body.String())
	if body != "[]" {
		t.Errorf("expected empty JSON array [], got %s", body)
	}
}

func TestListMeals_API_Empty(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	mealPlanRepo := repository.NewMealPlanRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, mealapp.New(mealPlanRepo), nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/meals", handler.ListMeals)

	request := httptest.NewRequest(http.MethodGet, "/api/meals?week=2026-03-09", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	body := strings.TrimSpace(recorder.Body.String())
	if body != "[]" {
		t.Errorf("expected empty JSON array [], got %s", body)
	}
}

func TestGetRecipe_API_NotFound(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/recipes/{id}", handler.GetRecipe)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes/nonexistent-id", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestListCalendar_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-calendar",
		Email:       "calendar@example.com",
		Name:        "Calendar User",
		Role:        userapp.RoleMember,
	}))(t)

	dueDate := assert.Must(time.Parse("2006-01-02", "2026-03-15"))(t)
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "March chore",
		CreatedByUserID: user.ID,
		DueDate:         &dueDate,
		Status:          choredomain.StatusPending,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), repository.NewUserRepository(database), repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.calendarView = services.NewCalendarView(nil, handler.choreService, nil, handler.mealService, time.Now)

	router := chi.NewRouter()
	router.Get("/api/calendar", handler.ListCalendar)

	request := httptest.NewRequest(http.MethodGet, "/api/calendar?month=2026-03", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var body map[string]interface{}
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&body))

	chores, ok := body["chores"]
	if !ok {
		t.Fatal("expected chores key in response")
	}
	if len(chores.([]interface{})) != 1 {
		t.Errorf("expected 1 chore, got %d", len(chores.([]interface{})))
	}
}

func TestListCalendar_API_InvalidMonthParam(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), repository.NewUserRepository(database), repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.calendarView = services.NewCalendarView(nil, handler.choreService, nil, handler.mealService, time.Now)

	router := chi.NewRouter()
	router.Get("/api/calendar", handler.ListCalendar)

	request := httptest.NewRequest(http.MethodGet, "/api/calendar?month=not-a-month", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", recorder.Code)
	}
}

func TestListCalendar_API_DefaultsToCurrentMonth(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), repository.NewUserRepository(database), repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.calendarView = services.NewCalendarView(nil, handler.choreService, nil, handler.mealService, time.Now)

	router := chi.NewRouter()
	router.Get("/api/calendar", handler.ListCalendar)

	request := httptest.NewRequest(http.MethodGet, "/api/calendar", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", recorder.Code)
	}
}

func TestListCalendar_API_EmptyResult(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), repository.NewUserRepository(database), repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.calendarView = services.NewCalendarView(nil, handler.choreService, nil, handler.mealService, time.Now)

	router := chi.NewRouter()
	router.Get("/api/calendar", handler.ListCalendar)

	request := httptest.NewRequest(http.MethodGet, "/api/calendar?month=2020-01", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var body map[string]interface{}
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&body))

	chores, ok := body["chores"]
	if !ok {
		t.Fatal("expected chores key in response")
	}
	if chores == nil {
		t.Error("expected chores to be [] not null")
	}
	if len(chores.([]interface{})) != 0 {
		t.Errorf("expected 0 chores, got %d", len(chores.([]interface{})))
	}
}

func TestDashboardStats_EmptyListsAreNotNull(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)

	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), userRepo, repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.dashboard = testDashboard(handler, nil)

	router := chi.NewRouter()
	router.Get("/api/dashboard", handler.DashboardStats)

	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var body map[string]json.RawMessage
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&body))

	if string(body["chores_due_today_list"]) == "null" {
		t.Error("chores_due_today_list must be [] not null — iOS non-optional [Chore] cannot decode null")
	}
	if string(body["chores_overdue_list"]) == "null" {
		t.Error("chores_overdue_list must be [] not null — iOS non-optional [Chore] cannot decode null")
	}
}

func TestDashboardStatsIncludesCollectionsDueTomorrow(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	seriesRepo := repository.NewChoreSeriesRepository(database)
	userRepo := repository.NewUserRepository(database)
	settings := repository.NewSettingsRepository(database)
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	tomorrow := time.Now().In(location).AddDate(0, 0, 1).Format("2006-01-02")
	if err := services.NewBinScheduleAdapter(settings).Save(context.Background(), bins.Schedule{Collections: []bins.Collection{
		{Date: tomorrow, Type: "food_caddy", Name: "Food caddy"},
		{Date: "2099-01-01", Type: "grey", Name: "Non-recyclable waste"},
	}, Enabled: true, UploadedAt: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil,
		choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo), nil, nil, nil, nil, nil, nil, nil, "", "")
	handler.dashboard = testDashboard(handler, settings)

	router := chi.NewRouter()
	router.Get("/api/dashboard", handler.DashboardStats)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/dashboard", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Collections []dashboardBinResponse `json:"bin_collections_tomorrow"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Collections) != 1 || body.Collections[0].Name != "Food caddy" {
		t.Fatalf("tomorrow collections = %+v", body.Collections)
	}
}

func TestListRecipes_NilIngredientItemsAreEmptyArray(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-recipe-items",
		Email:       "items@example.com",
		Name:        "Items User",
		Role:        userapp.RoleMember,
	}))(t)

	assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Recipe With Group",
		CreatedByUserID: user.ID,
		Ingredients: []recipeapp.IngredientGroup{
			{Name: "Main", Items: nil},
		},
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Get("/api/recipes", handler.ListRecipes)

	request := httptest.NewRequest(http.MethodGet, "/api/recipes", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	body := recorder.Body.String()
	if strings.Contains(body, `"items":null`) {
		t.Error(`ingredient items must be [] not null — iOS non-optional [String] cannot decode null`)
	}
}

func TestAPIHandler_ClientConfig(t *testing.T) {
	tests := []struct {
		name         string
		clientID     string
		oidcIssuer   string
		wantStatus   int
		wantClientID string
		wantIssuer   string
	}{
		{
			name:         "returns client config as JSON",
			clientID:     "familyhub-ios",
			oidcIssuer:   "https://auth.example.com/application/o/familyhub",
			wantStatus:   http.StatusOK,
			wantClientID: "familyhub-ios",
			wantIssuer:   "https://auth.example.com/application/o/familyhub",
		},
		{
			name:       "empty config still returns 200",
			clientID:   "",
			oidcIssuer: "",
			wantStatus: http.StatusOK,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, test.clientID, test.oidcIssuer)

			request := httptest.NewRequest(http.MethodGet, "/api/client-config", nil)
			recorder := httptest.NewRecorder()
			handler.ClientConfig(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("want status %d, got %d", test.wantStatus, recorder.Code)
			}

			var body struct {
				ClientID string `json:"clientID"`
				Issuer   string `json:"issuer"`
			}
			if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
				t.Fatalf("decoding response: %v", err)
			}
			if body.ClientID != test.wantClientID {
				t.Errorf("want clientID %q, got %q", test.wantClientID, body.ClientID)
			}
			if body.Issuer != test.wantIssuer {
				t.Errorf("want issuer %q, got %q", test.wantIssuer, body.Issuer)
			}
		})
	}
}

func TestDashboardStats_IncludesChores(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-dashboard",
		Email:       "dashboard@example.com",
		Name:        "Dashboard User",
		Role:        userapp.RoleMember,
	}))(t)

	today := time.Now().Truncate(24 * time.Hour)
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Due today chore",
		CreatedByUserID: user.ID,
		DueDate:         &today,
		Status:          choredomain.StatusPending,
	}))(t)

	yesterday := today.AddDate(0, 0, -1)
	assert.Must(choreRepo.Create(ctx, choreapp.Chore{
		Name:            "Overdue chore",
		CreatedByUserID: user.ID,
		DueDate:         &yesterday,
		Status:          choredomain.StatusOverdue,
	}))(t)

	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, nil, nil, choreapp.NewChoreService(choreRepo, repository.NewChoreAssignmentRepository(database), userRepo, repository.NewChoreSeriesRepository(database)), nil, nil, nil, nil, nil, nil, nil, "", "")

	handler.dashboard = testDashboard(handler, nil)

	router := chi.NewRouter()
	router.Get("/api/dashboard", handler.DashboardStats)

	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var body map[string]interface{}
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&body))

	checkDashboardChores(t, body)
}

func checkDashboardChores(t *testing.T, body map[string]interface{}) {
	dueTodayList, found := body["chores_due_today_list"]
	if !found {
		t.Fatal("expected chores_due_today_list in response")
	}
	if len(dueTodayList.([]interface{})) != 1 {
		t.Errorf("expected 1 chore due today, got %d", len(dueTodayList.([]interface{})))
	}

	overdueList, found := body["chores_overdue_list"]
	if !found {
		t.Fatal("expected chores_overdue_list in response")
	}
	if len(overdueList.([]interface{})) != 1 {
		t.Errorf("expected 1 overdue chore, got %d", len(overdueList.([]interface{})))
	}

	if count, ok := body["chores_due_today"]; !ok {
		t.Fatal("expected chores_due_today count in response")
	} else if int(count.(float64)) != 1 {
		t.Errorf("expected chores_due_today count 1, got %v", count)
	}

	if count, ok := body["chores_overdue"]; !ok {
		t.Fatal("expected chores_overdue count in response")
	} else if int(count.(float64)) != 1 {
		t.Errorf("expected chores_overdue count 1, got %v", count)
	}
}

func TestCreateRecipe_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-create-recipe",
		Email:       "create@example.com",
		Name:        "Creator",
		Role:        userapp.RoleMember,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Post("/api/recipes", func(writer http.ResponseWriter, httpRequest *http.Request) {
		ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
		handler.CreateRecipe(writer, httpRequest.WithContext(ctx))
	})

	body := `{"title":"Pasta Carbonara","steps":["Boil pasta","Mix eggs"],"ingredients":[{"name":"Main","items":["pasta","eggs"]}],"mealType":"dinner","servings":4,"prepTime":"10 min","cookTime":"20 min","sourceURL":"https://example.com"}`
	request := httptest.NewRequest(http.MethodPost, "/api/recipes", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var recipe recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if recipe.Title != "Pasta Carbonara" {
		t.Errorf("expected title Pasta Carbonara, got %s", recipe.Title)
	}
	if recipe.MealType == nil || string(*recipe.MealType) != "dinner" {
		t.Errorf("expected mealType dinner, got %v", recipe.MealType)
	}
	if recipe.Servings == nil || *recipe.Servings != 4 {
		t.Errorf("expected servings 4, got %v", recipe.Servings)
	}
	if len(recipe.Steps) != 2 {
		t.Errorf("expected 2 steps, got %d", len(recipe.Steps))
	}
}

func TestCreateRecipe_API_MissingTitle(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-create-recipe-notitle",
		Email:       "notitle@example.com",
		Name:        "No Title",
		Role:        userapp.RoleMember,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Post("/api/recipes", func(writer http.ResponseWriter, httpRequest *http.Request) {
		ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
		handler.CreateRecipe(writer, httpRequest.WithContext(ctx))
	})

	body := `{"steps":["step 1"]}`
	request := httptest.NewRequest(http.MethodPost, "/api/recipes", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing title, got %d", recorder.Code)
	}
}

func TestCreateRecipe_API_WithImage(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-create-recipe-img",
		Email:       "img@example.com",
		Name:        "Img User",
		Role:        userapp.RoleMember,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Post("/api/recipes", func(writer http.ResponseWriter, httpRequest *http.Request) {
		ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
		handler.CreateRecipe(writer, httpRequest.WithContext(ctx))
	})

	body := `{"title":"Photo Recipe","imageData":"data:image/png;base64,iVBORw0KGgo="}`
	request := httptest.NewRequest(http.MethodPost, "/api/recipes", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var recipe recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if !recipe.HasImage {
		t.Error("expected HasImage to be true after uploading image data")
	}

	imageData := assert.Must(recipeRepo.FindImageData(ctx, recipe.ID))(t)
	if imageData != "data:image/png;base64,iVBORw0KGgo=" {
		t.Errorf("expected stored image data URI, got %q", imageData)
	}
}

func TestUpdateRecipe_API(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-update-recipe",
		Email:       "update@example.com",
		Name:        "Updater",
		Role:        userapp.RoleMember,
	}))(t)

	created := assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Old Title",
		CreatedByUserID: user.ID,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Put("/api/recipes/{id}", handler.UpdateRecipe)

	body := `{"title":"New Title","steps":["step 1"],"servings":2,"prepTime":"5 min"}`
	request := httptest.NewRequest(http.MethodPut, "/api/recipes/"+created.ID, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var recipe recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if recipe.Title != "New Title" {
		t.Errorf("expected title New Title, got %s", recipe.Title)
	}
	if recipe.Servings == nil || *recipe.Servings != 2 {
		t.Errorf("expected servings 2, got %v", recipe.Servings)
	}
}

func TestUpdateRecipe_API_NotFound(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Put("/api/recipes/{id}", handler.UpdateRecipe)

	body := `{"title":"Nope"}`
	request := httptest.NewRequest(http.MethodPut, "/api/recipes/nonexistent", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
}

func TestUpdateRecipe_API_ImageHandling(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	recipeRepo := repository.NewRecipeRepository(database)
	userRepo := repository.NewUserRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-update-recipe-img",
		Email:       "updimg@example.com",
		Name:        "Img Updater",
		Role:        userapp.RoleMember,
	}))(t)

	created := assert.Must(recipeRepo.Create(ctx, recipeapp.SavedRecipe{
		Title:           "Img Recipe",
		CreatedByUserID: user.ID,
	}))(t)

	handler := NewAPIHandler(nil, nil, nil, nil, nil, nil, nil, recipeapp.NewCatalogue(recipeRepo, recipeRepo, nil), nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Put("/api/recipes/{id}", handler.UpdateRecipe)

	body := `{"title":"Img Recipe","imageData":"data:image/png;base64,iVBORw0KGgo="}`
	request := httptest.NewRequest(http.MethodPut, "/api/recipes/"+created.ID, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var recipe recipeapp.SavedRecipe
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if !recipe.HasImage {
		t.Error("expected HasImage true after setting image")
	}

	body = `{"title":"Img Recipe","imageData":""}`
	request = httptest.NewRequest(http.MethodPut, "/api/recipes/"+created.ID, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&recipe))
	if recipe.HasImage {
		t.Error("expected HasImage false after clearing image")
	}
}

func TestCreateChore_API_FullOptions(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	choreRepo := repository.NewChoreRepository(database)
	userRepo := repository.NewUserRepository(database)
	categoryRepo := repository.NewCategoryRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	seriesRepo := repository.NewChoreSeriesRepository(database)
	ctx := context.Background()

	user := assert.Must(userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-fullopts",
		Email:       "fullopts@example.com",
		Name:        "Full Options User",
		Role:        userapp.RoleMember,
	}))(t)

	category := assert.Must(categoryRepo.Create(ctx, categoryapp.Category{Name: "Kitchen", CreatedByUserID: user.ID}))(t)

	choreService := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo)
	handler := NewAPIHandler(userapp.New(userRepo), categoryapp.New(categoryRepo), nil, nil, nil, choreService, nil, nil, nil, nil, nil, nil, nil, "", "")

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
			ctx := context.WithValue(httpRequest.Context(), middleware.UserContextKey, user)
			next.ServeHTTP(writer, httpRequest.WithContext(ctx))
		})
	})
	router.Post("/api/chores", handler.CreateChore)

	body := `{
		"name": "Mop floors",
		"description": "Whole kitchen",
		"categoryId": "` + category.ID + `",
		"assignees": ["` + user.ID + `"],
		"dueDate": "2026-06-01",
		"dueTime": "18:30",
		"recurrenceType": "weekly",
		"recurrenceInterval": 2,
		"recurrenceDays": ["monday", "thursday"],
		"recurrenceUntil": "2026-12-31",
		"recurOnComplete": true
	}`
	request := httptest.NewRequest(http.MethodPost, "/api/chores", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var created choreapp.Chore
	assert.NoError(t, json.NewDecoder(recorder.Body).Decode(&created), "decoding response")

	checkFullChoreOptions(t, seriesRepo, ctx, category, created)
}

func checkFullChoreOptions(t *testing.T, seriesRepo *repository.SQLiteChoreSeriesRepository, ctx context.Context, category categoryapp.Category, created choreapp.Chore) {
	if created.RecurrenceType != choredomain.RecurrenceWeekly {
		t.Errorf("expected weekly recurrence, got %q", created.RecurrenceType)
	}
	if created.CategoryID == nil || *created.CategoryID != category.ID {
		t.Errorf("expected category %q, got %v", category.ID, created.CategoryID)
	}
	if created.DueTime == nil || *created.DueTime != "18:30" {
		t.Errorf("expected due time 18:30, got %v", created.DueTime)
	}
	if !strings.Contains(created.RecurrenceValue, "monday") || !strings.Contains(created.RecurrenceValue, "thursday") {
		t.Errorf("expected recurrence days in value, got %q", created.RecurrenceValue)
	}
	if !strings.Contains(created.RecurrenceValue, "\"interval\":2") {
		t.Errorf("expected interval 2 in value, got %q", created.RecurrenceValue)
	}

	if created.SeriesID == nil {
		t.Fatalf("expected series id to be set for recurring chore")
	}
	series, err := seriesRepo.FindByID(ctx, *created.SeriesID)
	assert.NoError(t, err, "loading series")
	if !series.RecurOnComplete {
		t.Errorf("expected recurOnComplete true on series")
	}
	if series.RecurrenceUntil == nil {
		t.Errorf("expected recurrenceUntil set on series")
	}
}

func TestExchangeTokenForWebDoesNotRevokeIOSToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(database)
	tokenRepo := repository.NewAPITokenRepository(database)
	user, err := userRepo.Create(context.Background(), userapp.User{OIDCSubject: "web-login-subject", Email: "web@example.com", Name: "Web User", Role: userapp.RoleAdmin})
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}
	existing, err := tokenRepo.Create(context.Background(), identityapp.TokenRecord{Name: "iOS App", TokenHash: repository.HashToken("ios-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatalf("creating iOS token: %v", err)
	}
	identity := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
		if httpRequest.Header.Get("Authorization") != "Bearer oidc-token" {
			t.Errorf("unexpected userinfo authorization: %q", httpRequest.Header.Get("Authorization"))
		}
		writer.Header().Set("Content-Type", "application/json")
		assert.Write(t, writer, `{"sub":"web-login-subject","email":"web@example.com","name":"Web User"}`)
	}))
	defer identity.Close()
	handler := NewAPIHandler(userapp.New(userRepo), nil, nil, identityapp.NewTokenAdministration(tokenRepo, services.NewCredentialSecret, repository.HashToken), nil, nil, nil, nil, nil, nil, nil, identityapp.New(services.NewOIDCProvider(identity.URL, nil), userRepo, tokenRepo, services.NewCredentialSecret, repository.HashToken), nil, "web-client", "https://identity.example")
	request := httptest.NewRequest(http.MethodPost, "/api/auth/exchange?client=web", nil)
	request.Header.Set("Authorization", "Bearer oidc-token")
	response := httptest.NewRecorder()
	handler.ExchangeToken(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	stillThere, err := tokenRepo.FindByTokenHash(context.Background(), repository.HashToken("ios-token"))
	if err != nil || stillThere.ID != existing.ID {
		t.Fatalf("web login revoked iOS token: %#v, %v", stillThere, err)
	}
	webTokens, err := tokenRepo.FindByUserIDAndName(context.Background(), user.ID, "Web App")
	if err != nil || len(webTokens) != 1 {
		t.Fatalf("expected one web token, got %d, %v", len(webTokens), err)
	}
}
