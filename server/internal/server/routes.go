package server

import (
	"net"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/bensuskins/family-hub/internal/adapters/apidocs"
	"github.com/bensuskins/family-hub/internal/adapters/httpapi"
	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
)

// endpoints holds the handlers that the routes refer to.
type endpoints struct {
	api            *httpapi.APIHandler
	household      *httpapi.HouseholdHandler
	reminders      *httpapi.ChoreReminderHandler
	bins           *httpapi.BinCollectionsHandler
	broadcasts     *httpapi.BroadcastHandler
	backups        *httpapi.BackupHandler
	goals          *httpapi.GoalHandler
	bills          *httpapi.BillHandler
	upkeep         *httpapi.UpkeepHandler
	profiles       *httpapi.ProfileHandler
	images         *httpapi.ImageHandler
	calendars      *httpapi.CalendarSubscriptionsAPIHandler
	scratchpad     *httpapi.ScratchpadHandler
	displayCommute *httpapi.DisplayCommuteHandler
	displays       *httpapi.DisplayPairingHandler
	commute        *httpapi.CommuteHandler
}

func newRouter(cfg config.Config, authenticator middleware.Authenticator, users middleware.Users, endpoints endpoints) *chi.Mux {
	router := chi.NewRouter()
	router.Use(middleware.ClientAddress(cfg.TrustedProxies))
	router.Use(chimiddleware.Logger)
	httpMetrics := observability.NewHTTPMetrics()
	router.Use(httpMetrics.Middleware)
	router.Use(chimiddleware.Recoverer)
	router.Use(middleware.BrowserCORS(cfg.WebOrigin))
	router.Use(chimiddleware.Compress(5))
	router.Use(middleware.SecurityHeaders)
	router.Use(limitByAddress(100))
	router.NotFound(func(writer http.ResponseWriter, _ *http.Request) {
		httpresponse.Error(writer, http.StatusNotFound, "route not found")
	})
	router.MethodNotAllowed(func(writer http.ResponseWriter, _ *http.Request) {
		httpresponse.Error(writer, http.StatusMethodNotAllowed, "method not allowed")
	})

	router.Get("/health", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		httpresponse.Write(writer, []byte("ok"))
	})
	router.Get("/metrics", httpMetrics.ServeHTTP)
	if cfg.APIDocsEnabled {
		router.Get("/api/openapi.json", apidocs.SpecificationHandler)
		router.Get("/api/docs", apidocs.ExplorerHandler)
		router.Get("/api/docs/swagger-ui-bundle.js", apidocs.JavaScriptHandler)
		router.Get("/api/docs/swagger-ui.css", apidocs.StylesheetHandler)
	}
	router.Get("/api/client-config", endpoints.api.ClientConfig)
	router.With(limitByAddress(10)).Post("/api/auth/exchange", endpoints.api.ExchangeToken)

	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireUser(authenticator, users))
		endpoints.householdRoutes(routes)
		endpoints.choreRoutes(routes)
		endpoints.goalRoutes(routes)
		endpoints.billRoutes(routes)
		endpoints.upkeepRoutes(routes)
		endpoints.foodRoutes(routes)
		endpoints.inventoryRoutes(routes)
		routes.Group(func(routes chi.Router) {
			routes.Use(middleware.RequireAdmin)
			endpoints.adminRoutes(routes)
			endpoints.displayAdminRoutes(routes)
		})
	})
	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireDisplay(authenticator))
		endpoints.displayRoutes(routes)
	})
	router.With(limitByAddress(5)).Post("/api/display-pairing/challenges", endpoints.displays.CreateChallenge)
	router.With(limitByAddress(10)).Post("/api/display-pairing/challenges/{id}/claim", endpoints.displays.Claim)
	return router
}

func (endpoints endpoints) householdRoutes(routes chi.Router) {
	routes.Get("/avatar/{userID}", endpoints.profiles.Serve)
	routes.Get("/api/home-info", endpoints.household.HomeInfo)
	routes.Get("/api/weather", endpoints.household.Weather)
	routes.Get("/api/departures", endpoints.household.Departures)
	endpoints.household.RegisterShopping(routes)
	routes.Get("/api/me", endpoints.api.Me)
	routes.Post("/api/profile/avatar", endpoints.api.UploadAvatar)
	routes.Delete("/api/profile/avatar", endpoints.api.DeleteAvatar)
	routes.Get("/api/scratchpad", endpoints.scratchpad.Get)
	routes.Put("/api/scratchpad", endpoints.scratchpad.Save)
	routes.Get("/api/settings", endpoints.api.GetSettings)
	routes.Get("/api/chore-reminders", endpoints.reminders.Settings)
	routes.Get("/api/bin-collections", endpoints.bins.Get)
	routes.Put("/api/notification-devices/{id}", endpoints.reminders.Register)
	routes.Delete("/api/notification-devices/{id}", endpoints.reminders.Remove)
	routes.Get("/api/users", endpoints.api.ListUsers)
	routes.Get("/api/users/{id}", endpoints.api.GetUser)
	routes.Get("/api/categories", endpoints.api.ListCategories)
	routes.Get("/api/dashboard", endpoints.api.DashboardStats)
	routes.Get("/api/commute/trains/from/{origin}/to/{destination}", endpoints.commute.ListTrains)
	routes.Get("/api/calendar", endpoints.api.ListCalendar)
}

func (endpoints endpoints) choreRoutes(routes chi.Router) {
	routes.Get("/api/chore-definitions", endpoints.api.ListChoreDefinitions)
	routes.Post("/api/chore-definitions", endpoints.api.CreateChoreDefinition)
	routes.Get("/api/chore-definitions/{id}", endpoints.api.GetChoreDefinition)
	routes.Put("/api/chore-definitions/{id}", endpoints.api.UpdateChoreDefinition)
	routes.Delete("/api/chore-definitions/{id}", endpoints.api.DeleteChoreDefinition)
	routes.Get("/api/chore-history", endpoints.api.ChoreHistory)
	routes.Post("/api/chores/{id}/skip", endpoints.api.SkipChore)
	routes.Get("/api/chores", endpoints.api.ListChores)
	routes.Post("/api/chores", endpoints.api.CreateChore)
	routes.Get("/api/chores/{id}", endpoints.api.GetChore)
	routes.Put("/api/chores/{id}", endpoints.api.UpdateChore)
	routes.Delete("/api/chores/{id}", endpoints.api.DeleteChore)
	routes.Post("/api/chores/{id}/complete", endpoints.api.CompleteChore)
}

func (endpoints endpoints) goalRoutes(routes chi.Router) {
	routes.Get("/api/goals", endpoints.goals.List)
	routes.Post("/api/goals", endpoints.goals.Create)
	routes.Get("/api/goals/{id}", endpoints.goals.Get)
	routes.Put("/api/goals/{id}", endpoints.goals.Update)
	routes.Delete("/api/goals/{id}", endpoints.goals.Archive)
	routes.Post("/api/goals/{id}/pause", endpoints.goals.Pause)
	routes.Post("/api/goals/{id}/resume", endpoints.goals.Resume)
	routes.Get("/api/goals/{id}/history", endpoints.goals.History)
	routes.Post("/api/goals/{id}/progress", endpoints.goals.LogProgress)
	routes.Delete("/api/goals/{id}/progress/{entryID}", endpoints.goals.UndoProgress)
	routes.Get("/api/goal-preferences", endpoints.goals.Preferences)
	routes.Put("/api/goal-preferences", endpoints.goals.UpdatePreferences)
}

func (endpoints endpoints) billRoutes(routes chi.Router) {
	routes.Get("/api/bills", endpoints.bills.List)
	routes.Post("/api/bills", endpoints.bills.Create)
	routes.Put("/api/bills/split", endpoints.bills.SaveSplit)
	routes.Put("/api/bills/people/{userID}", endpoints.bills.SavePay)
	routes.Delete("/api/bills/people/{userID}", endpoints.bills.RemovePerson)
	routes.Put("/api/bills/{id}", endpoints.bills.Update)
	routes.Delete("/api/bills/{id}", endpoints.bills.Delete)
}

func (endpoints endpoints) upkeepRoutes(routes chi.Router) {
	routes.Get("/api/upkeep", endpoints.upkeep.List)
	routes.Post("/api/upkeep/jobs", endpoints.upkeep.Create)
	routes.Put("/api/upkeep/jobs/{id}", endpoints.upkeep.Update)
	routes.Delete("/api/upkeep/jobs/{id}", endpoints.upkeep.Delete)
	routes.Post("/api/upkeep/jobs/{id}/complete", endpoints.upkeep.Complete)
	routes.Delete("/api/upkeep/history/{id}", endpoints.upkeep.Undo)
}

func (endpoints endpoints) foodRoutes(routes chi.Router) {
	routes.Get("/api/meals", endpoints.api.ListMeals)
	routes.Post("/api/meals", endpoints.api.SaveMeal)
	routes.Delete("/api/meals", endpoints.api.DeleteMeal)
	routes.Post("/api/recipes/extract", endpoints.api.ExtractRecipe)
	routes.Get("/api/recipes", endpoints.api.ListRecipes)
	routes.Get("/api/recipes/{id}", endpoints.api.GetRecipe)
	routes.Post("/api/recipes", endpoints.api.CreateRecipe)
	routes.Put("/api/recipes/{id}", endpoints.api.UpdateRecipe)
	routes.Delete("/api/recipes/{id}", endpoints.api.DeleteRecipe)
	routes.Get("/api/recipes/{id}/image", endpoints.images.ServeRecipeImage)
}

func (endpoints endpoints) inventoryRoutes(routes chi.Router) {
	routes.Get("/api/inventory", endpoints.api.ListInventory)
	routes.Post("/api/inventory/areas", endpoints.api.CreateInventoryArea)
	routes.Put("/api/inventory/areas/{id}", endpoints.api.UpdateInventoryArea)
	routes.Delete("/api/inventory/areas/{id}", endpoints.api.DeleteInventoryArea)
	routes.Post("/api/inventory/areas/{id}/items", endpoints.api.CreateInventoryItem)
	routes.Put("/api/inventory/items/{id}", endpoints.api.UpdateInventoryItem)
	routes.Patch("/api/inventory/items/{id}/stock", endpoints.api.UpdateInventoryStock)
	routes.Delete("/api/inventory/items/{id}", endpoints.api.DeleteInventoryItem)
}

func (endpoints endpoints) adminRoutes(routes chi.Router) {
	routes.Post("/api/users/{id}/promote", endpoints.api.PromoteUser)
	routes.Post("/api/users/{id}/demote", endpoints.api.DemoteUser)
	routes.Patch("/api/settings", endpoints.api.PatchSettings)
	routes.Patch("/api/chore-reminders", endpoints.reminders.Update)
	routes.Post("/api/bin-collections", endpoints.bins.Upload)
	routes.Patch("/api/bin-collections", endpoints.bins.Update)
	routes.Put("/api/upkeep/reminders", endpoints.upkeep.SaveReminders)
	routes.With(limitByAddress(5)).Post("/api/notifications/broadcast", endpoints.broadcasts.Send)
	routes.Patch("/api/home-info", endpoints.household.UpdateHomeInfo)
	routes.Post("/api/categories", endpoints.api.CreateCategory)
	routes.Put("/api/categories/{id}", endpoints.api.UpdateCategory)
	routes.Delete("/api/categories/{id}", endpoints.api.DeleteCategory)
	routes.Get("/api/tokens", endpoints.api.ListTokens)
	routes.Post("/api/tokens", endpoints.api.CreateToken)
	routes.Delete("/api/tokens/{id}", endpoints.api.DeleteToken)
	routes.Get("/api/calendars", endpoints.calendars.List)
	routes.Post("/api/calendars", endpoints.calendars.Create)
	routes.Patch("/api/calendars/{id}/color", endpoints.calendars.UpdateColor)
	routes.Post("/api/calendars/{id}/refresh", endpoints.calendars.Refresh)
	routes.Delete("/api/calendars/{id}", endpoints.calendars.Delete)
	routes.Get("/api/admin/backup", endpoints.backups.Backup)
	routes.Post("/api/admin/restore", endpoints.backups.Restore)
}

func (endpoints endpoints) displayAdminRoutes(routes chi.Router) {
	routes.Post("/api/display-pairing/challenges/{id}/approve", endpoints.displays.Approve)
	routes.Get("/api/displays", endpoints.displays.List)
	routes.Patch("/api/displays/{id}", endpoints.displays.UpdateSections)
	routes.Patch("/api/displays/{id}/name", endpoints.displays.UpdateName)
	routes.Get("/api/displays/{id}/commute", endpoints.displays.AdminCommutePreferences)
	routes.Put("/api/displays/{id}/commute", endpoints.displays.UpdateCommutePreferences)
	routes.Delete("/api/displays/{id}", endpoints.displays.Revoke)
}

// displayRoutes serves the wall displays, which sign in with a display token.
func (endpoints endpoints) displayRoutes(routes chi.Router) {
	routes.Get("/api/display/settings", endpoints.displays.Settings)
	routes.Get("/api/display/home-info", endpoints.household.HomeInfo)
	routes.Get("/api/display/weather", endpoints.household.Weather)
	routes.Get("/api/display/departures", endpoints.household.Departures)
	routes.Get("/api/display/bin-collections", endpoints.bins.GetForDisplay)
	routes.Get("/api/display/chores", endpoints.api.ListChores)
	routes.Get("/api/display/dashboard", endpoints.api.DashboardStats)
	routes.Get("/api/display/people", endpoints.api.ListDisplayPeople)
	routes.Post("/api/display/chores/{id}/complete", endpoints.api.CompleteDisplayChore)
	routes.Get("/api/display/meals", endpoints.api.ListMeals)
	routes.Post("/api/display/meals", endpoints.api.SaveDisplayMeal)
	routes.Get("/api/display/calendar", endpoints.api.ListCalendar)
	routes.Get("/api/display/shopping", endpoints.household.ListShopping)
	routes.Post("/api/display/shopping/items", endpoints.household.CreateShopping)
	routes.Patch("/api/display/shopping/items/{id}", endpoints.household.UpdateShopping)
	routes.Get("/api/display/inventory", endpoints.api.ListInventory)
	routes.Put("/api/display/inventory/items/{id}/stock", endpoints.api.UpdateInventoryStock)
	routes.Get("/api/display/commute", endpoints.displays.CommutePreferences)
	routes.Get("/api/display/trains", endpoints.displayCommute.Trains)
	routes.Get("/api/display/scratchpad", endpoints.scratchpad.Get)
	routes.Put("/api/display/scratchpad", endpoints.scratchpad.Save)
	routes.Get("/api/display/recipes", endpoints.api.ListRecipes)
	routes.Get("/api/display/recipes/{id}", endpoints.api.GetRecipe)
}

// limitByAddress counts requests per minute from the connecting address.
func limitByAddress(requests int) func(http.Handler) http.Handler {
	return httprate.LimitBy(requests, time.Minute, func(request *http.Request) (string, error) {
		host, _, err := net.SplitHostPort(request.RemoteAddr)
		if err != nil {
			host = request.RemoteAddr
		}
		return httprate.CanonicalizeIP(host), nil
	})
}
