package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/httpresponse"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/go-chi/chi/v5"
)

type APIHandler struct {
	users            *userapp.Service
	categories       *categoryapp.Service
	calendarView     *calendarapp.ViewService
	tokens           *identityapp.TokenAdministration
	generalSettings  *householdapp.Service
	dashboard        *dashboardapp.Service
	choreService     *choreapp.ChoreService
	mealService      *mealapp.Service
	recipes          *recipeapp.Catalogue
	inventoryService *inventoryapp.Service
	stockService     *inventoryapp.StockService
	recipeExtractor  *recipeapp.Service
	identity         *identityapp.Service
	clientID         string
	oidcIssuer       string
}

const (
	maxJSONRequestBytes int64 = 10 << 20
)

func NewAPIHandler(
	users *userapp.Service,
	categories *categoryapp.Service,
	calendarView *calendarapp.ViewService,
	tokens *identityapp.TokenAdministration,
	generalSettings *householdapp.Service,
	choreService *choreapp.ChoreService,
	mealService *mealapp.Service,
	recipes *recipeapp.Catalogue,
	inventoryService *inventoryapp.Service,
	stockService *inventoryapp.StockService,
	recipeExtractor *recipeapp.Service,
	identity *identityapp.Service,
	dashboard *dashboardapp.Service,
	clientID string,
	oidcIssuer string,
) *APIHandler {
	return &APIHandler{
		users:            users,
		categories:       categories,
		calendarView:     calendarView,
		tokens:           tokens,
		generalSettings:  generalSettings,
		choreService:     choreService,
		mealService:      mealService,
		recipes:          recipes,
		inventoryService: inventoryService,
		stockService:     stockService,
		recipeExtractor:  recipeExtractor,
		identity:         identity,
		dashboard:        dashboard,
		clientID:         clientID,
		oidcIssuer:       oidcIssuer,
	}
}

func (handler *APIHandler) ClientConfig(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{
		"clientID": handler.clientID,
		"issuer":   handler.oidcIssuer,
	})
}

func (handler *APIHandler) ExchangeToken(writer http.ResponseWriter, request *http.Request) {
	authHeader := request.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeJSONError(writer, http.StatusUnauthorized, "missing bearer token")
		return
	}
	result, err := handler.identity.Exchange(request.Context(), strings.TrimPrefix(authHeader, "Bearer "), request.URL.Query().Get("client"))
	if err != nil {
		switch {
		case errors.Is(err, identityapp.ErrInvalidToken):
			writeJSONError(writer, http.StatusUnauthorized, "invalid token")
		case errors.Is(err, identityapp.ErrProviderRequest):
			writeAPIError(writer, request, http.StatusInternalServerError, "internal error", err)
		case errors.Is(err, identityapp.ErrProviderUnavailable):
			writeAPIError(writer, request, http.StatusBadGateway, "identity provider unavailable", err)
		case errors.Is(err, identityapp.ErrProviderResponse):
			writeAPIError(writer, request, http.StatusBadGateway, "invalid identity provider response", err)
		case errors.Is(err, identityapp.ErrLookup):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to look up user", err)
		case errors.Is(err, identityapp.ErrCount):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to determine user role", err)
		case errors.Is(err, identityapp.ErrCreateUser):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to create user", err)
		case errors.Is(err, identityapp.ErrReplaceToken):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to replace client token", err)
		case errors.Is(err, identityapp.ErrGenerateToken):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to generate token", err)
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to create token", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, map[string]interface{}{"token": result.Token, "user": mapIdentityUser(result.User)})
}

func (handler *APIHandler) Me(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)
	writeJSON(writer, http.StatusOK, user)
}

func (handler *APIHandler) ListChores(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	filter := choreapp.ChoreFilter{}

	if status := request.URL.Query().Get("status"); status != "" {
		s := choredomain.Status(status)
		filter.Status = &s
	}
	if assignedTo := request.URL.Query().Get("assigned_to"); assignedTo != "" {
		filter.AssignedToUser = &assignedTo
	}

	chores, err := handler.choreService.FindChores(ctx, filter)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chores", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChores(chores))
}

func (handler *APIHandler) GetChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	chore, err := handler.choreService.FindChore(ctx, chi.URLParam(request, "id"))
	if err != nil {
		writeJSONError(writer, http.StatusNotFound, "chore not found")
		return
	}
	if chore.Status == choredomain.StatusSkipped || chore.Status == choredomain.StatusSuperseded {
		writeJSONError(writer, 409, "chore is no longer outstanding")
		return
	}
	writeJSON(writer, http.StatusOK, mapChore(chore))
}

func (handler *APIHandler) ListUsers(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	users, err := handler.users.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load users", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapUsers(users))
}

func (handler *APIHandler) GetUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user, err := handler.users.Find(ctx, chi.URLParam(request, "id"))
	if err != nil {
		writeJSONError(writer, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(user))
}

func (handler *APIHandler) ListCategories(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categories, err := handler.categories.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load categories", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapCategories(categories))
}

func (handler *APIHandler) DashboardStats(writer http.ResponseWriter, request *http.Request) {
	stats, err := handler.dashboard.Stats(request.Context(), request.URL.Query().Get("departures") == "true")
	if err != nil {
		if len(stats.Unavailable) == 0 {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load household dashboard", err)
			return
		}
		slog.WarnContext(request.Context(), "partial dashboard", "sections", stats.Unavailable, "error", err)
	}
	writeJSON(writer, http.StatusOK, mapDashboard(stats))
}

func (handler *APIHandler) CreateToken(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var name string
	if ct := request.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		var body struct {
			Name string `json:"name"`
		}
		if !decodeJSONBody(writer, request, &body) {
			return
		}
		name = body.Name
	} else {
		name = request.FormValue("name")
	}
	if name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := handler.tokens.Create(ctx, name, user.ID)
	if err != nil {
		message := "failed to create token"
		if errors.Is(err, identityapp.ErrGenerateToken) {
			message = "failed to generate token"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(writer, http.StatusCreated, map[string]interface{}{"id": created.ID, "name": created.Name, "token": created.Token})
}

func (handler *APIHandler) DeleteToken(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	id := chi.URLParam(request, "id")

	if err := handler.tokens.Delete(ctx, id); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete token", err)
		return
	}

	writer.WriteHeader(http.StatusOK)
}

func (handler *APIHandler) CompleteChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)
	choreID := chi.URLParam(request, "id")

	if err := handler.choreService.CompleteChore(ctx, choreID, user.ID); err != nil {
		switch {
		case errors.Is(err, choreapp.ErrChoreAlreadyComplete):
			writeJSONError(writer, http.StatusConflict, "chore is already complete")
		case errors.Is(err, choreapp.ErrChoreNotFound):
			writeJSONError(writer, http.StatusNotFound, "chore not found")
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to complete chore", err)
		}
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) ListMeals(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	weekParam := request.URL.Query().Get("week")
	if weekParam == "" {
		weekParam = time.Now().Format(DateFormat)
	}

	weekStart, err := time.Parse(DateFormat, weekParam)
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid week format, use YYYY-MM-DD")
		return
	}

	weekEnd := weekStart.AddDate(0, 0, 6)

	meals, err := handler.mealService.FindAll(ctx, mealapp.Filter{
		DateFrom: weekStart.Format(DateFormat),
		DateTo:   weekEnd.Format(DateFormat),
	})
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load meals", err)
		return
	}
	if meals == nil {
		meals = []mealapp.Meal{}
	}

	writeJSON(writer, http.StatusOK, mealResponses(meals))
}

func (handler *APIHandler) ListCalendar(writer http.ResponseWriter, request *http.Request) {
	query := calendarapp.ViewQuery{View: request.URL.Query().Get("view"), Date: request.URL.Query().Get("date"), Month: request.URL.Query().Get("month"), Year: request.URL.Query().Get("year")}
	query.OnFailure = func(source calendarapp.ViewFailureSource, failure error) {
		switch source {
		case calendarapp.ViewFailureLocation:
			message := "loading household timezone for calendar API"
			if errors.Is(failure, calendarapp.ErrViewLocationDecode) {
				message = "decoding household timezone for calendar API"
			}
			slog.Error(message, "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		case calendarapp.ViewFailureEvents:
			observability.RecordDependencyFailure(request, "calendar_feed")
			slog.Error("fetching calendar events for API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		case calendarapp.ViewFailureMeals:
			slog.Error("fetching meals for calendar API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		}
	}
	result, err := handler.calendarView.List(request.Context(), query)
	if err != nil {
		switch {
		case errors.Is(err, calendarapp.ErrViewDate):
			writeJSONError(writer, http.StatusBadRequest, "invalid date format, use YYYY-MM-DD")
		case errors.Is(err, calendarapp.ErrViewMonth):
			writeJSONError(writer, http.StatusBadRequest, "invalid month format, use YYYY-MM")
		case errors.Is(err, calendarapp.ErrViewYear):
			writeJSONError(writer, http.StatusBadRequest, "invalid year format, use YYYY")
		case errors.Is(err, calendarapp.ErrViewForecast):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore forecast", err)
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chores", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapCalendarView(result))
}

func availabilityStatus(available bool) string {
	if !available {
		return "unavailable"
	}
	return "available"
}

func (handler *APIHandler) ListRecipes(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.recipes.List(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipes", err)
		return
	}
	responses := make([]recipeResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, mapRecipeResponse(item))
	}
	writeJSON(writer, http.StatusOK, responses)
}

func (handler *APIHandler) GetRecipe(writer http.ResponseWriter, request *http.Request) {
	item, err := handler.recipes.Detail(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		if errors.Is(err, recipeapp.ErrNotFound) {
			writeJSONError(writer, http.StatusNotFound, "recipe not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapRecipeResponse(item))
}

func (handler *APIHandler) SaveMeal(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body struct {
		Date     string `json:"date"`
		MealType string `json:"mealType"`
		Name     string `json:"name"`
		RecipeID string `json:"recipeID,omitempty"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}

	if body.Date == "" || body.MealType == "" || body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "date, mealType, and name are required")
		return
	}

	meal := mealapp.Meal{
		Date:            body.Date,
		MealType:        mealapp.Type(body.MealType),
		Name:            body.Name,
		CreatedByUserID: user.ID,
	}
	if body.RecipeID != "" {
		meal.RecipeID = &body.RecipeID
	}

	saved, err := handler.mealService.Save(ctx, meal)
	if err != nil {
		if errors.Is(err, mealapp.ErrSave) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to save meal", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to retrieve saved meal", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mealResponseFor(saved))
}

func (handler *APIHandler) DeleteMeal(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	date := request.URL.Query().Get("date")
	mealType := request.URL.Query().Get("mealType")

	if date == "" || mealType == "" {
		writeJSONError(writer, http.StatusBadRequest, "date and mealType query params are required")
		return
	}

	if err := handler.mealService.Delete(ctx, date, mealapp.Type(mealType)); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete meal", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

type choreAPIBody struct {
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	CategoryID           *string  `json:"categoryId,omitempty"`
	Assignees            []string `json:"assignees,omitempty"`
	DueDate              *string  `json:"dueDate,omitempty"`
	DueTime              *string  `json:"dueTime,omitempty"`
	RecurrenceType       string   `json:"recurrenceType,omitempty"`
	RecurrenceInterval   int      `json:"recurrenceInterval,omitempty"`
	RecurrenceDays       []string `json:"recurrenceDays,omitempty"`
	RecurrenceDayOfMonth int      `json:"recurrenceDayOfMonth,omitempty"`
	RecurrenceUnit       string   `json:"recurrenceUnit,omitempty"`
	RecurrenceUntil      *string  `json:"recurrenceUntil,omitempty"`
	RecurrenceCount      *int     `json:"recurrenceCount,omitempty"`
	RecurOnComplete      bool     `json:"recurOnComplete,omitempty"`
}

// Absent optional fields clear their target so an edit can remove a value.
func (b choreAPIBody) applyTo(chore *choreapp.Chore) {
	recurrenceType := choredomain.RecurrenceNone
	if b.RecurrenceType != "" {
		recurrenceType = choredomain.RecurrenceType(b.RecurrenceType)
	}
	chore.RecurrenceType = recurrenceType
	chore.RecurrenceValue = buildRecurrenceValueFrom(
		recurrenceType, b.RecurrenceInterval, b.RecurrenceDays, b.RecurrenceDayOfMonth, b.RecurrenceUnit,
	)
	chore.RecurOnComplete = b.RecurOnComplete

	chore.CategoryID = nonEmpty(b.CategoryID)
	chore.DueTime = nonEmpty(b.DueTime)
	chore.DueDate = editedDate(b.DueDate, chore.DueDate)
	chore.RecurrenceUntil = editedDate(b.RecurrenceUntil, chore.RecurrenceUntil)
	chore.RecurrenceCount = nil
	if b.RecurrenceCount != nil && *b.RecurrenceCount > 0 {
		chore.RecurrenceCount = b.RecurrenceCount
	}
}

func nonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

// editedDate keeps the current date when the new one cannot be read.
func editedDate(value *string, current *time.Time) *time.Time {
	if nonEmpty(value) == nil {
		return nil
	}
	date, err := time.Parse(DateFormat, *value)
	if err != nil {
		return current
	}
	return &date
}

func (handler *APIHandler) CreateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body choreAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	chore := choreapp.Chore{
		Name:            body.Name,
		Description:     body.Description,
		CreatedByUserID: user.ID,
	}
	body.applyTo(&chore)

	created, err := handler.choreService.CreateChore(ctx, chore, body.Assignees)
	if err != nil {
		writeAPIError(writer, request, 500, "failed to create chore", err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapChore(created))
}

func (handler *APIHandler) UpdateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	choreID := chi.URLParam(request, "id")

	chore, err := handler.choreService.FindChore(ctx, choreID)
	if err != nil {
		if errors.Is(err, choreapp.ErrChoreNotFound) {
			writeJSONError(writer, http.StatusNotFound, "chore not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore", err)
		}
		return
	}

	if chore.Status == choredomain.StatusSkipped || chore.Status == choredomain.StatusSuperseded {
		writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
		return
	}
	var body choreAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	chore.Name = body.Name
	chore.Description = body.Description
	body.applyTo(&chore)
	updated, err := handler.choreService.UpdateExistingChore(ctx, chore, body.Assignees)
	if err != nil {
		if errors.Is(err, choreapp.ErrChoreAlreadyComplete) {
			writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
			return
		}
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChore(updated))
}

func (handler *APIHandler) DeleteChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	choreID := chi.URLParam(request, "id")

	task, err := handler.choreService.FindChore(ctx, choreID)
	if err != nil {
		if errors.Is(err, choreapp.ErrChoreNotFound) {
			writeJSONError(writer, http.StatusNotFound, "chore not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore", err)
		}
		return
	}
	if err := handler.choreService.DeleteExistingChore(ctx, task); err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) CreateRecipe(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body recipeRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Title == "" {
		writeJSONError(writer, http.StatusBadRequest, "title is required")
		return
	}
	recipe := body.recipe()
	recipe.CreatedByUserID = user.ID
	created, err := handler.recipes.Create(ctx, recipe, body.ImageData)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create recipe", err)
		return
	}
	if created.ImageError != nil {
		slog.Error("saving recipe image via API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusCreated, "error", created.ImageError)
	}
	writeJSON(writer, http.StatusCreated, mapRecipeResponse(created.Recipe))
}

func (handler *APIHandler) ExtractRecipe(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.URL == "" {
		writeJSONError(writer, http.StatusBadRequest, "url is required")
		return
	}

	recipe, err := handler.recipeExtractor.Import(request.Context(), body.URL)
	if err != nil {
		slog.Error("extracting recipe", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusUnprocessableEntity, "error_type", fmt.Sprintf("%T", err))
		writeJSONError(writer, http.StatusUnprocessableEntity, "failed to extract recipe from URL")
		return
	}

	writeJSON(writer, http.StatusOK, struct {
		Title       string   `json:"title"`
		Ingredients []string `json:"ingredients"`
		Steps       []string `json:"steps"`
		PrepTime    string   `json:"prepTime,omitempty"`
		CookTime    string   `json:"cookTime,omitempty"`
		Servings    *int     `json:"servings,omitempty"`
		ImageURL    string   `json:"imageURL,omitempty"`
	}{recipe.Title, recipe.Ingredients, recipe.Steps, recipe.PrepTime, recipe.CookTime, recipe.Servings, recipe.ImageURL})
}

func (handler *APIHandler) UpdateRecipe(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	recipeID := chi.URLParam(request, "id")
	existing, err := handler.recipes.PrepareUpdate(ctx, recipeID)
	if err != nil {
		if errors.Is(err, recipeapp.ErrNotFound) {
			writeJSONError(writer, http.StatusNotFound, "recipe not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
		}
		return
	}
	var body recipeRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Title == "" {
		writeJSONError(writer, http.StatusBadRequest, "title is required")
		return
	}
	updated, err := handler.recipes.Update(ctx, existing, body.recipe(), body.ImageData)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update recipe", err)
		return
	}
	if updated.ImageError != nil {
		message := "updating recipe image via API"
		if body.ImageData != nil && *body.ImageData == "" {
			message = "clearing recipe image via API"
		}
		slog.Error(message, "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", updated.ImageError)
	}
	response := mapRecipeResponse(updated.Recipe)
	if updated.ReloadFallback {
		normalizeLegacyRecipeFallback(&response)
	}
	writeJSON(writer, http.StatusOK, response)
}

func (handler *APIHandler) DeleteRecipe(writer http.ResponseWriter, request *http.Request) {
	result, err := handler.recipes.Delete(request.Context(), chi.URLParam(request, "id"))
	if result.MealUnlinkError != nil {
		slog.Error("clearing recipe from meal plans via API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusNoContent, "error", result.MealUnlinkError)
	}
	if err != nil {
		writeRecipeDeleteError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) UploadAvatar(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	request.Body = http.MaxBytesReader(writer, request.Body, maxAvatarBytes+64*1024)
	if err := request.ParseMultipartForm(maxAvatarBytes + 1024); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "image exceeds size limit")
			return
		}
		writeJSONError(writer, http.StatusBadRequest, "failed to parse form")
		return
	}

	imageBytes, contentType, ok := readUploadedImage(writer, request, "avatar", maxAvatarBytes)
	if !ok {
		return
	}

	dataURI := encodeDataURI(contentType, imageBytes)
	updated, err := handler.users.SaveAvatar(ctx, user.ID, dataURI)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to save avatar", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (handler *APIHandler) DeleteAvatar(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	if err := handler.users.RemoveAvatar(ctx, user.ID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to remove avatar", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) PromoteUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	userID := chi.URLParam(request, "id")

	updated, err := handler.users.ChangeRole(ctx, userID, userapp.RoleAdmin)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to promote user", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (handler *APIHandler) DemoteUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	userID := chi.URLParam(request, "id")

	updated, err := handler.users.ChangeRole(ctx, userID, userapp.RoleMember)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to demote user", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (handler *APIHandler) GetSettings(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	settings, err := handler.generalSettings.GeneralSettings(ctx)
	if err != nil {
		message := "failed to load family name setting"
		if errors.Is(err, householdapp.ErrMealWeekSetting) {
			message = "failed to load meal week setting"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"meal_week_start": settings.MealWeekStart, "family_name": settings.FamilyName})
}

func (handler *APIHandler) PatchSettings(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	var body map[string]json.RawMessage
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	updates := make(map[string]string)
	for _, key := range []string{householdapp.FamilyNameKey, householdapp.MealWeekStartKey} {
		if raw, supplied := body[key]; supplied {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil || value == "" || (key == householdapp.MealWeekStartKey && !householdapp.ValidMealWeekStart(value)) {
				writeJSONError(writer, http.StatusBadRequest, "invalid "+key)
				return
			}
			updates[key] = value
		}
	}
	if len(updates) == 0 {
		writeJSONError(writer, http.StatusBadRequest, "at least one setting is required")
		return
	}
	if err := handler.generalSettings.UpdateGeneralSettings(ctx, updates); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update settings", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) CreateCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := handler.categories.Create(ctx, body.Name, user.ID)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create category", err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapCategory(created))
}

func (handler *APIHandler) UpdateCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categoryID := chi.URLParam(request, "id")

	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	category, err := handler.categories.Update(ctx, categoryID, body.Name)
	if err != nil {
		message := "failed to update category"
		if errors.Is(err, categoryapp.ErrReload) {
			message = "failed to reload category"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapCategory(category))
}

func (handler *APIHandler) DeleteCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categoryID := chi.URLParam(request, "id")

	if err := handler.categories.Delete(ctx, categoryID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete category", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) ListTokens(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	tokens, err := handler.tokens.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load tokens", err)
		return
	}
	if tokens == nil {
		tokens = []identityapp.TokenRecord{}
	}
	writeJSON(writer, http.StatusOK, mapTokens(tokens))
}

func writeJSON(writer http.ResponseWriter, status int, data interface{}) {
	httpresponse.JSON(writer, status, data)
}

func writeJSONError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func writeAPIError(writer http.ResponseWriter, request *http.Request, status int, message string, err error) {
	slog.Error("API request failed", "method", request.Method, "route", observability.RoutePattern(request), "status", status, "error", err)
	writeJSONError(writer, status, message)
}

func decodeJSONBody(writer http.ResponseWriter, request *http.Request, dest interface{}) bool {
	return decodeJSONBodyWithLimit(writer, request, dest, maxJSONRequestBytes)
}

func decodeJSONBodyWithLimit(writer http.ResponseWriter, request *http.Request, dest interface{}, maximumBytes int64) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximumBytes)
	decoder := json.NewDecoder(request.Body)
	if err := decoder.Decode(dest); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "request body exceeds size limit")
			return false
		}
		writeJSONError(writer, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "request body exceeds size limit")
		} else {
			writeJSONError(writer, http.StatusBadRequest, "invalid JSON body")
		}
		return false
	}
	return true
}

func writeRecipeDeleteError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, recipeapp.ErrNotFound):
		writeJSONError(writer, http.StatusNotFound, "recipe not found")
	case errors.Is(err, recipeapp.ErrLookup):
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete recipe", err)
	}
}
