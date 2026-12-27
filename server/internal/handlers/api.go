package handlers

import (
	"net/http"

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
