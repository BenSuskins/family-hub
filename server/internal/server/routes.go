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
	widgetDevices  *httpapi.WidgetDeviceHandler
	bins           *httpapi.BinCollectionsHandler
	broadcasts     *httpapi.BroadcastHandler
	backups        *httpapi.BackupHandler
	goals          *httpapi.GoalHandler
	bills          *httpapi.BillHandler
	upkeep         *httpapi.UpkeepHandler
	profiles       *httpapi.ProfileHandler
	images         *httpapi.ImageHandler
	cookPages      *httpapi.CookPageHandler
	calendars      *httpapi.CalendarSubscriptionsHandler
	scratchpad     *httpapi.ScratchpadHandler
	displayCommute *httpapi.DisplayCommuteHandler
	displays       *httpapi.DisplayPairingHandler
	commute        *httpapi.CommuteHandler
}

func newRouter(
	cfg config.Config,
	authenticator middleware.Authenticator,
	users middleware.Users,
	endpoints endpoints,
	householdChanged func(),
) *chi.Mux {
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
	router.Get("/cook/{code}", endpoints.cookPages.Page)
	router.Get("/cook/{code}/image", endpoints.cookPages.Image)

	endpoints.signedInRoutes(router, authenticator, users, middleware.ReportChanges(householdChanged))
	router.With(limitByAddress(5)).Post("/api/display-pairing/challenges", endpoints.displays.CreateChallenge)
	router.With(limitByAddress(10)).Post("/api/display-pairing/challenges/{id}/claim", endpoints.displays.Claim)
	return router
}

func (e endpoints) signedInRoutes(
	router chi.Router,
	authenticator middleware.Authenticator,
	users middleware.Users,
	reportChanges func(http.Handler) http.Handler,
) {
	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireUser(authenticator, users))
		e.householdRoutes(routes)
		e.recipeToolRoutes(routes)
		routes.Group(func(routes chi.Router) {
			routes.Use(reportChanges)
			e.household.RegisterShopping(routes)
			e.choreRoutes(routes)
			e.goalRoutes(routes)
			e.billRoutes(routes)
			e.upkeepRoutes(routes)
			e.foodRoutes(routes)
			e.inventoryRoutes(routes)
		})
		routes.Group(func(routes chi.Router) {
			routes.Use(middleware.RequireAdmin)
			e.adminRoutes(routes)
			e.displayAdminRoutes(routes)
			routes.Group(func(routes chi.Router) {
				routes.Use(reportChanges)
				e.adminPlanRoutes(routes)
			})
		})
	})
	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireDisplay(authenticator))
		e.displayRoutes(routes)
		routes.Group(func(routes chi.Router) {
			routes.Use(reportChanges)
			e.displayChangeRoutes(routes)
		})
	})
}

func (e endpoints) householdRoutes(routes chi.Router) {
	routes.Get("/avatar/{userID}", e.profiles.Serve)
	routes.Get("/api/home-info", e.household.HomeInfo)
	routes.Get("/api/weather", e.household.Weather)
	routes.Get("/api/departures", e.household.Departures)
	routes.Get("/api/me", e.api.Me)
	routes.Post("/api/profile/avatar", e.api.UploadAvatar)
	routes.Delete("/api/profile/avatar", e.api.DeleteAvatar)
	routes.Get("/api/scratchpad", e.scratchpad.Get)
	routes.Put("/api/scratchpad", e.scratchpad.Save)
	routes.Get("/api/settings", e.api.GetSettings)
	routes.Get("/api/chore-reminders", e.reminders.Settings)
	routes.Get("/api/bin-collections", e.bins.Get)
	routes.Put("/api/notification-devices/{id}", e.reminders.Register)
	routes.Delete("/api/notification-devices/{id}", e.reminders.Remove)
	routes.Put("/api/widget-devices/{id}", e.widgetDevices.Register)
	routes.Delete("/api/widget-devices/{id}", e.widgetDevices.Remove)
	routes.Get("/api/users", e.api.ListUsers)
	routes.Get("/api/users/{id}", e.api.GetUser)
	routes.Get("/api/categories", e.api.ListCategories)
	routes.Get("/api/dashboard", e.api.DashboardStats)
	routes.Get("/api/commute/trains/from/{origin}/to/{destination}", e.commute.ListTrains)
	routes.Get("/api/calendar", e.api.ListCalendar)
}

func (e endpoints) choreRoutes(routes chi.Router) {
	routes.Get("/api/chore-definitions", e.api.ListChoreDefinitions)
	routes.Post("/api/chore-definitions", e.api.CreateChoreDefinition)
	routes.Get("/api/chore-definitions/{id}", e.api.GetChoreDefinition)
	routes.Put("/api/chore-definitions/{id}", e.api.UpdateChoreDefinition)
	routes.Delete("/api/chore-definitions/{id}", e.api.DeleteChoreDefinition)
	routes.Get("/api/chore-history", e.api.ChoreHistory)
	routes.Post("/api/chores/{id}/skip", e.api.SkipChore)
	routes.Get("/api/chores", e.api.ListChores)
	routes.Post("/api/chores", e.api.CreateChore)
	routes.Get("/api/chores/{id}", e.api.GetChore)
	routes.Put("/api/chores/{id}", e.api.UpdateChore)
	routes.Delete("/api/chores/{id}", e.api.DeleteChore)
	routes.Post("/api/chores/{id}/complete", e.api.CompleteChore)
}

func (e endpoints) goalRoutes(routes chi.Router) {
	routes.Get("/api/goals", e.goals.List)
	routes.Post("/api/goals", e.goals.Create)
	routes.Get("/api/goals/{id}", e.goals.Get)
	routes.Put("/api/goals/{id}", e.goals.Update)
	routes.Delete("/api/goals/{id}", e.goals.Archive)
	routes.Post("/api/goals/{id}/pause", e.goals.Pause)
	routes.Post("/api/goals/{id}/resume", e.goals.Resume)
	routes.Get("/api/goals/{id}/history", e.goals.History)
	routes.Post("/api/goals/{id}/progress", e.goals.LogProgress)
	routes.Delete("/api/goals/{id}/progress/{entryID}", e.goals.UndoProgress)
	routes.Get("/api/goal-preferences", e.goals.Preferences)
	routes.Put("/api/goal-preferences", e.goals.UpdatePreferences)
}

func (e endpoints) billRoutes(routes chi.Router) {
	routes.Get("/api/bills", e.bills.List)
	routes.Post("/api/bills", e.bills.Create)
	routes.Put("/api/bills/split", e.bills.SaveSplit)
	routes.Put("/api/bills/people/{userID}", e.bills.SavePay)
	routes.Delete("/api/bills/people/{userID}", e.bills.RemovePerson)
	routes.Put("/api/bills/{id}", e.bills.Update)
	routes.Delete("/api/bills/{id}", e.bills.Delete)
}

func (e endpoints) upkeepRoutes(routes chi.Router) {
	routes.Get("/api/upkeep", e.upkeep.List)
	routes.Post("/api/upkeep/jobs", e.upkeep.Create)
	routes.Put("/api/upkeep/jobs/{id}", e.upkeep.Update)
	routes.Delete("/api/upkeep/jobs/{id}", e.upkeep.Delete)
	routes.Post("/api/upkeep/jobs/{id}/complete", e.upkeep.Complete)
	routes.Delete("/api/upkeep/history/{id}", e.upkeep.Undo)
}

func (e endpoints) foodRoutes(routes chi.Router) {
	routes.Get("/api/meals", e.api.ListMeals)
	routes.Post("/api/meals", e.api.SaveMeal)
	routes.Delete("/api/meals", e.api.DeleteMeal)
	routes.Get("/api/recipes", e.api.ListRecipes)
	routes.Get("/api/recipes/{id}", e.api.GetRecipe)
	routes.Post("/api/recipes", e.api.CreateRecipe)
	routes.Put("/api/recipes/{id}", e.api.UpdateRecipe)
	routes.Delete("/api/recipes/{id}", e.api.DeleteRecipe)
	routes.Get("/api/recipes/{id}/image", e.images.ServeRecipeImage)
}

// recipeToolRoutes save nothing, so widgets need no refresh after them.
func (e endpoints) recipeToolRoutes(routes chi.Router) {
	routes.Post("/api/recipes/extract", e.api.ExtractRecipe)
	routes.Post("/api/recipes/{id}/cook-link", e.cookPages.CreateLink)
}

func (e endpoints) inventoryRoutes(routes chi.Router) {
	routes.Get("/api/inventory", e.api.ListInventory)
	routes.Post("/api/inventory/areas", e.api.CreateInventoryArea)
	routes.Put("/api/inventory/areas/{id}", e.api.UpdateInventoryArea)
	routes.Delete("/api/inventory/areas/{id}", e.api.DeleteInventoryArea)
	routes.Post("/api/inventory/areas/{id}/items", e.api.CreateInventoryItem)
	routes.Put("/api/inventory/items/{id}", e.api.UpdateInventoryItem)
	routes.Patch("/api/inventory/items/{id}/stock", e.api.UpdateInventoryStock)
	routes.Delete("/api/inventory/items/{id}", e.api.DeleteInventoryItem)
}

func (e endpoints) adminRoutes(routes chi.Router) {
	routes.Post("/api/users/{id}/promote", e.api.PromoteUser)
	routes.Post("/api/users/{id}/demote", e.api.DemoteUser)
	routes.Patch("/api/settings", e.api.PatchSettings)
	routes.Patch("/api/chore-reminders", e.reminders.Update)
	routes.Put("/api/upkeep/reminders", e.upkeep.SaveReminders)
	routes.With(limitByAddress(5)).Post("/api/notifications/broadcast", e.broadcasts.Send)
	routes.Post("/api/categories", e.api.CreateCategory)
	routes.Put("/api/categories/{id}", e.api.UpdateCategory)
	routes.Delete("/api/categories/{id}", e.api.DeleteCategory)
	routes.Get("/api/tokens", e.api.ListTokens)
	routes.Post("/api/tokens", e.api.CreateToken)
	routes.Delete("/api/tokens/{id}", e.api.DeleteToken)
	routes.Get("/api/calendars", e.calendars.List)
	routes.Get("/api/admin/backup", e.backups.Backup)
}

// adminPlanRoutes change what widgets show.
func (e endpoints) adminPlanRoutes(routes chi.Router) {
	routes.Post("/api/bin-collections", e.bins.Upload)
	routes.Patch("/api/bin-collections", e.bins.Update)
	routes.Patch("/api/home-info", e.household.UpdateHomeInfo)
	routes.Post("/api/calendars", e.calendars.Create)
	routes.Patch("/api/calendars/{id}/color", e.calendars.UpdateColor)
	routes.Post("/api/calendars/{id}/refresh", e.calendars.Refresh)
	routes.Delete("/api/calendars/{id}", e.calendars.Delete)
	routes.Post("/api/admin/restore", e.backups.Restore)
}

func (e endpoints) displayAdminRoutes(routes chi.Router) {
	routes.Post("/api/display-pairing/challenges/{id}/approve", e.displays.Approve)
	routes.Get("/api/displays", e.displays.List)
	routes.Patch("/api/displays/{id}", e.displays.UpdateSections)
	routes.Patch("/api/displays/{id}/name", e.displays.UpdateName)
	routes.Get("/api/displays/{id}/commute", e.displays.AdminCommutePreferences)
	routes.Put("/api/displays/{id}/commute", e.displays.UpdateCommutePreferences)
	routes.Delete("/api/displays/{id}", e.displays.Revoke)
}

// displayRoutes serves the wall displays, which sign in with a display token.
func (e endpoints) displayRoutes(routes chi.Router) {
	routes.Get("/api/display/settings", e.displays.Settings)
	routes.Get("/api/display/home-info", e.household.HomeInfo)
	routes.Get("/api/display/weather", e.household.Weather)
	routes.Get("/api/display/departures", e.household.Departures)
	routes.Get("/api/display/bin-collections", e.bins.GetForDisplay)
	routes.Get("/api/display/chores", e.api.ListChores)
	routes.Get("/api/display/dashboard", e.api.DashboardStats)
	routes.Get("/api/display/people", e.api.ListDisplayPeople)
	routes.Get("/api/display/meals", e.api.ListMeals)
	routes.Get("/api/display/calendar", e.api.ListCalendar)
	routes.Get("/api/display/shopping", e.household.ListShopping)
	routes.Get("/api/display/inventory", e.api.ListInventory)
	routes.Get("/api/display/commute", e.displays.CommutePreferences)
	routes.Get("/api/display/trains", e.displayCommute.Trains)
	routes.Get("/api/display/scratchpad", e.scratchpad.Get)
	routes.Put("/api/display/scratchpad", e.scratchpad.Save)
	routes.Get("/api/display/recipes", e.api.ListRecipes)
	routes.Get("/api/display/recipes/{id}", e.api.GetRecipe)
}

// displayChangeRoutes change what widgets show.
func (e endpoints) displayChangeRoutes(routes chi.Router) {
	routes.Post("/api/display/chores/{id}/complete", e.api.CompleteDisplayChore)
	routes.Post("/api/display/meals", e.api.SaveDisplayMeal)
	routes.Post("/api/display/shopping/items", e.household.CreateShopping)
	routes.Patch("/api/display/shopping/items/{id}", e.household.UpdateShopping)
	routes.Put("/api/display/inventory/items/{id}/stock", e.api.UpdateInventoryStock)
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
