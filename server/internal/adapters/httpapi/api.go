package httpapi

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

// APIDependencies holds the operations that APIHandler exposes.
type APIDependencies struct {
	Users           *userapp.Service
	Categories      *categoryapp.Service
	CalendarView    *calendarapp.ViewService
	Tokens          *identityapp.TokenAdministration
	GeneralSettings *householdapp.Service
	Dashboard       *dashboardapp.Service
	Chores          *choreapp.Service
	Meals           *mealapp.Service
	Recipes         *recipeapp.Catalogue
	Inventory       *inventoryapp.Service
	Stock           *inventoryapp.StockService
	RecipeExtractor *recipeapp.Service
	Identity        *identityapp.Service
	ClientID        string
	OIDCIssuer      string
}

type APIHandler struct {
	users            *userapp.Service
	categories       *categoryapp.Service
	calendarView     *calendarapp.ViewService
	tokens           *identityapp.TokenAdministration
	generalSettings  *householdapp.Service
	dashboard        *dashboardapp.Service
	choreService     *choreapp.Service
	mealService      *mealapp.Service
	recipes          *recipeapp.Catalogue
	inventoryService *inventoryapp.Service
	stockService     *inventoryapp.StockService
	recipeExtractor  *recipeapp.Service
	identity         *identityapp.Service
	clientID         string
	oidcIssuer       string
}

func NewAPIHandler(dependencies APIDependencies) *APIHandler {
	return &APIHandler{
		users:            dependencies.Users,
		categories:       dependencies.Categories,
		calendarView:     dependencies.CalendarView,
		tokens:           dependencies.Tokens,
		generalSettings:  dependencies.GeneralSettings,
		dashboard:        dependencies.Dashboard,
		choreService:     dependencies.Chores,
		mealService:      dependencies.Meals,
		recipes:          dependencies.Recipes,
		inventoryService: dependencies.Inventory,
		stockService:     dependencies.Stock,
		recipeExtractor:  dependencies.RecipeExtractor,
		identity:         dependencies.Identity,
		clientID:         dependencies.ClientID,
		oidcIssuer:       dependencies.OIDCIssuer,
	}
}

func (a *APIHandler) ClientConfig(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{
		"clientID": a.clientID,
		"issuer":   a.oidcIssuer,
	})
}
