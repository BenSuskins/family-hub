package server

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
	_ "time/tzdata"

	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"

	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"

	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"

	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
	"github.com/google/uuid"

	notifications "github.com/bensuskins/family-hub/internal/application/notifications"

	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	weatherapp "github.com/bensuskins/family-hub/internal/application/weather"

	"github.com/bensuskins/family-hub/internal/apidocs"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	scratchapp "github.com/bensuskins/family-hub/internal/application/scratchpad"
	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/handlers"
	"github.com/bensuskins/family-hub/internal/httpresponse"
	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
)

type Server struct {
	router     *chi.Mux
	httpServer *http.Server
	calendar   *calendarapp.Service
}

type Dependencies struct {
	Now            func() time.Time
	ICalClient     *http.Client
	OIDCClient     *http.Client
	RailClient     *http.Client
	ProviderClient *http.Client
	RecipeClient   *http.Client
	ReminderSender notifications.ReminderSender
	MessageSender  notifications.MessageSender
}

type Worker struct {
	Name     string
	Interval time.Duration
	Timeout  time.Duration
	Run      func(context.Context) error
}

func Compose(ctx context.Context, database *sql.DB, cfg config.Config, dependencies Dependencies) (*Server, []Worker) {
	now := dependencies.Now
	if now == nil {
		now = time.Now
	}
	messageSender := dependencies.MessageSender
	icalClient := dependencies.ICalClient
	if icalClient == nil {
		icalClient = services.NewSafeHTTPClient(10 * time.Second)
	}
	recipeClient := dependencies.RecipeClient
	if recipeClient == nil {
		recipeClient = services.NewSafeHTTPClient(15 * time.Second)
	}
	oidcClient := dependencies.OIDCClient
	if oidcClient == nil {
		oidcClient = &http.Client{Timeout: 10 * time.Second}
	}
	railClient := dependencies.RailClient
	if railClient == nil {
		railClient = &http.Client{Timeout: 10 * time.Second}
	}
	userRepo := repository.NewUserRepository(database)
	categoryRepo := repository.NewCategoryRepository(database)
	choreRepo := repository.NewChoreRepository(database)
	assignmentRepo := repository.NewChoreAssignmentRepository(database)
	seriesRepo := repository.NewChoreSeriesRepository(database)
	tokenRepo := repository.NewAPITokenRepository(database)
	settingsRepo := repository.NewSettingsRepository(database)
	recipeRepo := repository.NewRecipeRepository(database)
	mealPlanRepo := repository.NewMealPlanRepository(database)
	inventoryRepo := repository.NewInventoryRepository(database)
	icalSubRepo := repository.NewICalSubscriptionRepository(database)
	notificationRepo := repository.NewNotificationRepository(database)
	reminderConfig := services.NewReminderConfig(settingsRepo)
	mealService := mealapp.New(mealPlanRepo)
	householdService := householdapp.New(settingsRepo, settingsRepo)
	inventoryService := inventoryapp.New(inventoryRepo)
	stockService := inventoryapp.NewStockService(inventoryRepo)

	choreService := choreapp.NewChoreService(choreRepo, assignmentRepo, userRepo, seriesRepo, choreapp.WithChoreTimezone(services.ChoreTimezone(settingsRepo)), choreapp.WithChoreClock(now))
	icalFetcher := calendarapp.New(ctx, icalSubRepo, services.NewICalAdapter(icalClient), now)
	recipeAdapter := services.NewRecipeExtractor(recipeClient)
	recipeExtractor := recipeapp.New(recipeAdapter, recipeAdapter)
	commuteService := commuteapp.New(services.NewHuxleyClient(cfg.HuxleyBaseURL, cfg.HuxleyAccessToken, railClient, now), now)
	commuteHandler := handlers.NewCommuteHandler(commuteService)
	pairingRepo := repository.NewDisplayPairingRepository(database)
	pairing := displayapp.NewPairing(pairingRepo, services.NewCredentialSecret, repository.HashToken, uuid.NewString, now)
	displaySettings := displayapp.NewSettings(pairingRepo)
	displayPairingHandler := handlers.NewDisplayPairingHandler(displaySettings, pairing)
	displayCommuteHandler := handlers.NewDisplayCommuteHandler(commuteapp.NewDisplayCommute(services.NewDisplayCommutePreferences(displaySettings), services.NewDisplayCommuteTimezone(settingsRepo), services.NewDisplayCommuteRail(commuteService), now))
	scratchpadHandler := handlers.NewScratchpadHandler(scratchapp.New(repository.NewScratchpadRepository(database)))
	identityService := identityapp.New(services.NewOIDCProvider(cfg.OIDCUserInfoURL, oidcClient), userRepo, tokenRepo, services.NewCredentialSecret, repository.HashToken)
	recipeCatalogue := recipeapp.NewCatalogue(recipeRepo, recipeRepo, mealService)
	binService := binsapp.New(services.NewBinScheduleAdapter(settingsRepo), services.BinCalendarParser{}, cfg.PushConfigured() || messageSender != nil, now)
	calendarSubscriptionsHandler := handlers.NewCalendarSubscriptionsAPIHandler(calendarapp.NewSubscriptions(icalSubRepo, icalFetcher, nil))
	imageHandler := handlers.NewImageHandler(recipeRepo)
	profileHandler := handlers.NewProfileHandler(userRepo)
	providerClient := dependencies.ProviderClient
	if providerClient == nil {
		providerClient = services.NewSafeHTTPClient(10 * time.Second)
	}
	weatherProvider := weatherapp.New(services.NewOpenMeteo(providerClient, "https://api.open-meteo.com/v1/forecast", now), now)
	drivingProvider := services.NewGoogleDriving(providerClient, cfg.GoogleMapsAPIKey, "https://maps.googleapis.com/maps/api/geocode/json", "https://routes.googleapis.com/directions/v2:computeRoutes")
	departureService := commuteapp.NewDepartureService(services.NewDepartureCalendar(icalFetcher), drivingProvider, now)
	sources := dashboardapp.Sources{
		Home: householdService, Bins: services.NewDashboardBins(binService),
		Chores: services.NewDashboardChores(choreService), Meals: services.NewDashboardMeals(mealService),
		Calendar: services.DashboardCalendar{Calendar: icalFetcher}, Weather: weatherProvider,
	}
	if cfg.GoogleMapsAPIKey != "" {
		sources.Departures = departureService
	}
	dashboard := dashboardapp.New(sources, now)
	apiHandler := handlers.NewAPIHandler(userapp.New(userRepo), categoryapp.New(categoryRepo), services.NewCalendarView(settingsRepo, choreService, icalFetcher, mealService, now), identityapp.NewTokenAdministration(tokenRepo, services.NewCredentialSecret, repository.HashToken), householdService, choreService, mealService, recipeCatalogue, inventoryService, stockService, recipeExtractor, identityService, dashboard, cfg.OIDCClientID, cfg.OIDCIssuer)
	householdHandler := handlers.NewHouseholdHandler(householdService, weatherProvider, departureService, shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, now))
	reminderHandler := handlers.NewChoreReminderHandler(notifications.NewReminderManagement(reminderConfig, settingsRepo, notificationRepo, repository.HashToken), cfg.PushConfigured() || messageSender != nil)
	binCollectionsHandler := handlers.NewBinCollectionsHandler(binService)
	broadcastHandler := handlers.NewBroadcastHandler(notifications.NewBroadcastService(repository.NewBroadcastRepository(database), notificationRepo, messageSender), messageSender != nil, now)
	backupHandler := handlers.NewBackupHandler(database, cfg.DatabasePath)

	goalService := goalapp.New(repository.NewGoalRepository(database), reminderConfig.HouseholdLocation, uuid.NewString, now)
	goalHandler := handlers.NewGoalHandler(goalService, cfg.PushConfigured() || messageSender != nil)

	router := chi.NewRouter()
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
	router.Get("/api/client-config", apiHandler.ClientConfig)
	router.With(limitByAddress(10)).Post("/api/auth/exchange", apiHandler.ExchangeToken)

	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireUser(tokenRepo, userRepo))

		routes.Get("/avatar/{userID}", profileHandler.Serve)
		routes.Get("/api/home-info", householdHandler.HomeInfo)
		routes.Get("/api/weather", householdHandler.Weather)
		routes.Get("/api/departures", householdHandler.Departures)
		householdHandler.RegisterShopping(routes)
		routes.Get("/api/me", apiHandler.Me)
		routes.Post("/api/profile/avatar", apiHandler.UploadAvatar)
		routes.Delete("/api/profile/avatar", apiHandler.DeleteAvatar)
		routes.Get("/api/scratchpad", scratchpadHandler.Get)
		routes.Put("/api/scratchpad", scratchpadHandler.Save)
		routes.Get("/api/settings", apiHandler.GetSettings)
		routes.Get("/api/chore-reminders", reminderHandler.Settings)
		routes.Get("/api/bin-collections", binCollectionsHandler.Get)
		routes.Put("/api/notification-devices/{id}", reminderHandler.Register)
		routes.Delete("/api/notification-devices/{id}", reminderHandler.Remove)
		routes.Get("/api/chore-definitions", apiHandler.ListChoreDefinitions)
		routes.Post("/api/chore-definitions", apiHandler.CreateChoreDefinition)
		routes.Get("/api/chore-definitions/{id}", apiHandler.GetChoreDefinition)
		routes.Put("/api/chore-definitions/{id}", apiHandler.UpdateChoreDefinition)
		routes.Delete("/api/chore-definitions/{id}", apiHandler.DeleteChoreDefinition)
		routes.Get("/api/chore-history", apiHandler.ChoreHistory)
		routes.Post("/api/chores/{id}/skip", apiHandler.SkipChore)
		routes.Get("/api/chores", apiHandler.ListChores)
		routes.Post("/api/chores", apiHandler.CreateChore)
		routes.Get("/api/chores/{id}", apiHandler.GetChore)
		routes.Put("/api/chores/{id}", apiHandler.UpdateChore)
		routes.Delete("/api/chores/{id}", apiHandler.DeleteChore)
		routes.Post("/api/chores/{id}/complete", apiHandler.CompleteChore)
		routes.Get("/api/goals", goalHandler.List)
		routes.Post("/api/goals", goalHandler.Create)
		routes.Get("/api/goals/{id}", goalHandler.Get)
		routes.Put("/api/goals/{id}", goalHandler.Update)
		routes.Delete("/api/goals/{id}", goalHandler.Archive)
		routes.Post("/api/goals/{id}/pause", goalHandler.Pause)
		routes.Post("/api/goals/{id}/resume", goalHandler.Resume)
		routes.Get("/api/goals/{id}/history", goalHandler.History)
		routes.Post("/api/goals/{id}/progress", goalHandler.LogProgress)
		routes.Delete("/api/goals/{id}/progress/{entryID}", goalHandler.UndoProgress)
		routes.Get("/api/goal-preferences", goalHandler.Preferences)
		routes.Put("/api/goal-preferences", goalHandler.UpdatePreferences)
		routes.Get("/api/users", apiHandler.ListUsers)
		routes.Get("/api/users/{id}", apiHandler.GetUser)
		routes.Get("/api/categories", apiHandler.ListCategories)
		routes.Get("/api/dashboard", apiHandler.DashboardStats)
		routes.Get("/api/commute/trains/from/{origin}/to/{destination}", commuteHandler.ListTrains)
		routes.Get("/api/meals", apiHandler.ListMeals)
		routes.Post("/api/meals", apiHandler.SaveMeal)
		routes.Delete("/api/meals", apiHandler.DeleteMeal)
		routes.Post("/api/recipes/extract", apiHandler.ExtractRecipe)
		routes.Get("/api/recipes", apiHandler.ListRecipes)
		routes.Get("/api/recipes/{id}", apiHandler.GetRecipe)
		routes.Post("/api/recipes", apiHandler.CreateRecipe)
		routes.Put("/api/recipes/{id}", apiHandler.UpdateRecipe)
		routes.Delete("/api/recipes/{id}", apiHandler.DeleteRecipe)
		routes.Get("/api/recipes/{id}/image", imageHandler.ServeRecipeImage)
		routes.Get("/api/calendar", apiHandler.ListCalendar)
		routes.Get("/api/inventory", apiHandler.ListInventory)
		routes.Post("/api/inventory/areas", apiHandler.CreateInventoryArea)
		routes.Put("/api/inventory/areas/{id}", apiHandler.UpdateInventoryArea)
		routes.Delete("/api/inventory/areas/{id}", apiHandler.DeleteInventoryArea)
		routes.Post("/api/inventory/areas/{id}/items", apiHandler.CreateInventoryItem)
		routes.Put("/api/inventory/items/{id}", apiHandler.UpdateInventoryItem)
		routes.Patch("/api/inventory/items/{id}/stock", apiHandler.UpdateInventoryStock)
		routes.Delete("/api/inventory/items/{id}", apiHandler.DeleteInventoryItem)

		routes.Group(func(routes chi.Router) {
			routes.Use(middleware.RequireAdmin)

			routes.Post("/api/users/{id}/promote", apiHandler.PromoteUser)
			routes.Post("/api/users/{id}/demote", apiHandler.DemoteUser)
			routes.Patch("/api/settings", apiHandler.PatchSettings)
			routes.Patch("/api/chore-reminders", reminderHandler.Update)
			routes.Post("/api/bin-collections", binCollectionsHandler.Upload)
			routes.Patch("/api/bin-collections", binCollectionsHandler.Update)
			routes.With(limitByAddress(5)).Post("/api/notifications/broadcast", broadcastHandler.Send)
			routes.Patch("/api/home-info", householdHandler.UpdateHomeInfo)
			routes.Post("/api/categories", apiHandler.CreateCategory)
			routes.Put("/api/categories/{id}", apiHandler.UpdateCategory)
			routes.Delete("/api/categories/{id}", apiHandler.DeleteCategory)
			routes.Get("/api/tokens", apiHandler.ListTokens)
			routes.Post("/api/tokens", apiHandler.CreateToken)
			routes.Delete("/api/tokens/{id}", apiHandler.DeleteToken)
			routes.Get("/api/calendars", calendarSubscriptionsHandler.List)
			routes.Post("/api/calendars", calendarSubscriptionsHandler.Create)
			routes.Patch("/api/calendars/{id}/color", calendarSubscriptionsHandler.UpdateColor)
			routes.Post("/api/calendars/{id}/refresh", calendarSubscriptionsHandler.Refresh)
			routes.Delete("/api/calendars/{id}", calendarSubscriptionsHandler.Delete)
			routes.Get("/api/admin/backup", backupHandler.Backup)
			routes.Post("/api/admin/restore", backupHandler.Restore)
		})
	})

	router.With(limitByAddress(5)).Post("/api/display-pairing/challenges", displayPairingHandler.CreateChallenge)
	router.With(limitByAddress(10)).Post("/api/display-pairing/challenges/{id}/claim", displayPairingHandler.Claim)
	router.Group(func(r chi.Router) {
		r.Use(middleware.RequireUser(tokenRepo, userRepo))
		r.Group(func(routes chi.Router) {
			routes.Use(middleware.RequireAdmin)
			routes.Post("/api/display-pairing/challenges/{id}/approve", displayPairingHandler.Approve)
			routes.Get("/api/displays", displayPairingHandler.List)
			routes.Patch("/api/displays/{id}", displayPairingHandler.UpdateSections)
			routes.Patch("/api/displays/{id}/name", displayPairingHandler.UpdateName)
			routes.Get("/api/displays/{id}/commute", displayPairingHandler.AdminCommutePreferences)
			routes.Put("/api/displays/{id}/commute", displayPairingHandler.UpdateCommutePreferences)
			routes.Delete("/api/displays/{id}", displayPairingHandler.Revoke)
		})
	})

	router.Group(func(routes chi.Router) {
		routes.Use(middleware.RequireDisplay(tokenRepo))
		routes.Get("/api/display/settings", displayPairingHandler.Settings)
		routes.Get("/api/display/home-info", householdHandler.HomeInfo)
		routes.Get("/api/display/weather", householdHandler.Weather)
		routes.Get("/api/display/departures", householdHandler.Departures)
		routes.Get("/api/display/bin-collections", binCollectionsHandler.GetForDisplay)
		routes.Get("/api/display/chores", apiHandler.ListChores)
		routes.Get("/api/display/dashboard", apiHandler.DashboardStats)
		routes.Get("/api/display/people", apiHandler.ListDisplayPeople)
		routes.Post("/api/display/chores/{id}/complete", apiHandler.CompleteDisplayChore)
		routes.Get("/api/display/meals", apiHandler.ListMeals)
		routes.Post("/api/display/meals", apiHandler.SaveDisplayMeal)
		routes.Get("/api/display/calendar", apiHandler.ListCalendar)
		routes.Get("/api/display/shopping", householdHandler.ListShopping)
		routes.Post("/api/display/shopping/items", householdHandler.CreateShopping)
		routes.Patch("/api/display/shopping/items/{id}", householdHandler.UpdateShopping)
		routes.Get("/api/display/inventory", apiHandler.ListInventory)
		routes.Put("/api/display/inventory/items/{id}/stock", apiHandler.UpdateInventoryStock)
		routes.Get("/api/display/commute", displayPairingHandler.CommutePreferences)
		routes.Get("/api/display/trains", displayCommuteHandler.Trains)
		routes.Get("/api/display/scratchpad", scratchpadHandler.Get)
		routes.Put("/api/display/scratchpad", scratchpadHandler.Save)
		routes.Get("/api/display/recipes", apiHandler.ListRecipes)
		routes.Get("/api/display/recipes/{id}", apiHandler.GetRecipe)
	})

	reminders := notifications.NewChoreReminderService(reminderConfig, services.NewReminderChores(choreRepo), notificationRepo, dependencies.ReminderSender, services.NewReminderPeople(userRepo))
	bins := notifications.NewBinReminderService(reminderConfig, notificationRepo, messageSender)
	goalCheckIns := notifications.NewGoalCheckInService(services.NewGoalCheckIns(goalService, reminderConfig.HouseholdLocation), notificationRepo, messageSender)
	goalAssignments := notifications.NewGoalAssignmentService(repository.NewGoalAssignmentRepository(database), notificationRepo, messageSender)
	workers := []Worker{
		{Name: "sending chore reminders", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return reminders.Check(ctx, now()) }},
		{Name: "sending bin reminders", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return bins.Check(ctx, now()) }},
		{Name: "sending goal check-ins", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return goalCheckIns.Check(ctx, now()) }},
		{Name: "sending goal assignments", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return goalAssignments.Check(ctx, now()) }},
		{Name: "updating goal periods", Interval: 5 * time.Minute, Run: goalService.Rollover},
		{Name: "updating overdue chores", Interval: 5 * time.Minute, Run: choreService.UpdateOverdueChores},
	}
	return &Server{router: router, httpServer: &http.Server{Addr: ":" + cfg.Port, Handler: router}, calendar: icalFetcher}, workers
}

func (server *Server) Start() error {
	slog.Info("starting server", "address", server.httpServer.Addr)
	return server.httpServer.ListenAndServe()
}

func (server *Server) Shutdown(ctx context.Context) error {
	httpError := server.httpServer.Shutdown(ctx)
	calendarError := server.calendar.Shutdown(ctx)
	return errors.Join(httpError, calendarError)
}
func (server *Server) Close() error { return server.httpServer.Close() }

func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	server.router.ServeHTTP(writer, request)
}

// limitByAddress counts requests per minute from the connecting address.
func limitByAddress(requests int) func(http.Handler) http.Handler {
	return httprate.Limit(requests, time.Minute, httprate.WithKeyFuncs(func(request *http.Request) (string, error) {
		host, _, err := net.SplitHostPort(request.RemoteAddr)
		if err != nil {
			host = request.RemoteAddr
		}
		return httprate.CanonicalizeIP(host), nil
	}))
}
