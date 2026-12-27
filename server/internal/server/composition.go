package server

import (
	"context"
	"database/sql"
	"net/http"
	"time"
	_ "time/tzdata"

	billapp "github.com/bensuskins/family-hub/internal/application/bills"
	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	inventoryapp "github.com/bensuskins/family-hub/internal/application/inventory"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	scratchapp "github.com/bensuskins/family-hub/internal/application/scratchpad"
	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	upkeepapp "github.com/bensuskins/family-hub/internal/application/upkeep"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	weatherapp "github.com/bensuskins/family-hub/internal/application/weather"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/handlers"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/google/uuid"
)

type repositories struct {
	users         *repository.SQLiteUserRepository
	categories    *repository.SQLiteCategoryRepository
	chores        *repository.SQLiteChoreRepository
	assignments   *repository.SQLiteChoreAssignmentRepository
	series        *repository.SQLiteChoreSeriesRepository
	tokens        *repository.SQLiteAPITokenRepository
	settings      *repository.SQLiteSettingsRepository
	recipes       *repository.SQLiteRecipeRepository
	inventory     *repository.SQLiteInventoryRepository
	calendars     *repository.SQLiteICalSubscriptionRepository
	notifications *repository.SQLiteNotificationRepository
}

func newRepositories(database *sql.DB) repositories {
	return repositories{
		users:         repository.NewUserRepository(database),
		categories:    repository.NewCategoryRepository(database),
		chores:        repository.NewChoreRepository(database),
		assignments:   repository.NewChoreAssignmentRepository(database),
		series:        repository.NewChoreSeriesRepository(database),
		tokens:        repository.NewAPITokenRepository(database),
		settings:      repository.NewSettingsRepository(database),
		recipes:       repository.NewRecipeRepository(database),
		inventory:     repository.NewInventoryRepository(database),
		calendars:     repository.NewICalSubscriptionRepository(database),
		notifications: repository.NewNotificationRepository(database),
	}
}

func (dependencies Dependencies) withDefaults() Dependencies {
	if dependencies.Now == nil {
		dependencies.Now = time.Now
	}
	if dependencies.ICalClient == nil {
		dependencies.ICalClient = services.NewSafeHTTPClient(10 * time.Second)
	}
	if dependencies.RecipeClient == nil {
		dependencies.RecipeClient = services.NewSafeHTTPClient(15 * time.Second)
	}
	if dependencies.OIDCClient == nil {
		dependencies.OIDCClient = &http.Client{Timeout: 10 * time.Second}
	}
	if dependencies.RailClient == nil {
		dependencies.RailClient = &http.Client{Timeout: 10 * time.Second}
	}
	if dependencies.ProviderClient == nil {
		dependencies.ProviderClient = services.NewSafeHTTPClient(10 * time.Second)
	}
	return dependencies
}

// application holds the services that more than one handler or worker shares.
type application struct {
	reminderConfig *services.ReminderConfig
	household      *householdapp.Service
	chores         *choreapp.ChoreService
	meals          *mealapp.Service
	goals          *goalapp.Service
	bins           *binsapp.Service
	calendar       *calendarapp.Service
	commute        *commuteapp.CommuteService
	weather        *weatherapp.Service
	departures     *commuteapp.DepartureService
	upkeep         *upkeepapp.Service
	pushEnabled    bool
}

func newApplication(ctx context.Context, database *sql.DB, cfg config.Config, stores repositories, dependencies Dependencies) application {
	now := dependencies.Now
	reminderConfig := services.NewReminderConfig(stores.settings)
	pushEnabled := cfg.PushConfigured() || dependencies.MessageSender != nil
	calendar := calendarapp.New(ctx, stores.calendars, services.NewICalAdapter(dependencies.ICalClient), now)
	driving := services.NewGoogleDriving(dependencies.ProviderClient, cfg.GoogleMapsAPIKey, "https://maps.googleapis.com/maps/api/geocode/json", "https://routes.googleapis.com/directions/v2:computeRoutes")
	return application{
		reminderConfig: reminderConfig,
		household:      householdapp.New(stores.settings, stores.settings),
		chores:         choreapp.NewChoreService(stores.chores, stores.assignments, stores.users, stores.series, choreapp.WithChoreTimezone(services.ChoreTimezone(stores.settings)), choreapp.WithChoreClock(now)),
		meals:          mealapp.New(repository.NewMealPlanRepository(database)),
		goals:          goalapp.New(repository.NewGoalRepository(database), reminderConfig.HouseholdLocation, uuid.NewString, now),
		bins:           binsapp.New(services.NewBinScheduleAdapter(stores.settings), services.BinCalendarParser{}, pushEnabled, now),
		calendar:       calendar,
		commute:        commuteapp.New(services.NewHuxleyClient(cfg.HuxleyBaseURL, cfg.HuxleyAccessToken, dependencies.RailClient, now), now),
		weather:        weatherapp.New(services.NewOpenMeteo(dependencies.ProviderClient, "https://api.open-meteo.com/v1/forecast", now), now),
		departures:     commuteapp.NewDepartureService(services.NewDepartureCalendar(calendar), driving, now),
		upkeep:         upkeepapp.New(repository.NewUpkeepRepository(database), reminderConfig.HouseholdLocation, uuid.NewString, now),
		pushEnabled:    pushEnabled,
	}
}

func newDashboard(cfg config.Config, app application, now func() time.Time) *dashboardapp.Service {
	sources := dashboardapp.Sources{
		Home: app.household, Bins: services.NewDashboardBins(app.bins),
		Chores: services.NewDashboardChores(app.chores), Meals: services.NewDashboardMeals(app.meals),
		Calendar: services.DashboardCalendar{Calendar: app.calendar}, Weather: app.weather,
	}
	if cfg.GoogleMapsAPIKey != "" {
		sources.Departures = app.departures
	}
	return dashboardapp.New(sources, now)
}

func newEndpoints(database *sql.DB, cfg config.Config, stores repositories, app application, dependencies Dependencies) endpoints {
	now := dependencies.Now
	sender := dependencies.MessageSender
	pairingStore := repository.NewDisplayPairingRepository(database)
	displaySettings := displayapp.NewSettings(pairingStore)
	return endpoints{
		api:       newAPIHandler(cfg, stores, app, dependencies),
		household: handlers.NewHouseholdHandler(app.household, app.weather, app.departures, shoppingapp.New(repository.NewShoppingRepository(database, repository.NewShoppingInventory), uuid.NewString, now)),
		reminders: handlers.NewChoreReminderHandler(notifications.NewReminderManagement(app.reminderConfig, stores.settings, stores.notifications, repository.HashToken), app.pushEnabled),
		bins:      handlers.NewBinCollectionsHandler(app.bins),
		broadcasts: handlers.NewBroadcastHandler(
			notifications.NewBroadcastService(repository.NewBroadcastRepository(database), stores.notifications, sender), sender != nil, now),
		backups:    handlers.NewBackupHandler(database, cfg.DatabasePath),
		goals:      handlers.NewGoalHandler(app.goals, app.pushEnabled),
		bills:      handlers.NewBillHandler(billapp.New(repository.NewBillRepository(database), uuid.NewString)),
		upkeep:     handlers.NewUpkeepHandler(app.upkeep, app.pushEnabled),
		profiles:   handlers.NewProfileHandler(stores.users),
		images:     handlers.NewImageHandler(stores.recipes),
		calendars:  handlers.NewCalendarSubscriptionsAPIHandler(calendarapp.NewSubscriptions(stores.calendars, app.calendar, nil)),
		scratchpad: handlers.NewScratchpadHandler(scratchapp.New(repository.NewScratchpadRepository(database))),
		displays:   handlers.NewDisplayPairingHandler(displaySettings, displayapp.NewPairing(pairingStore, services.NewCredentialSecret, repository.HashToken, uuid.NewString, now)),
		displayCommute: handlers.NewDisplayCommuteHandler(commuteapp.NewDisplayCommute(
			services.NewDisplayCommutePreferences(displaySettings), services.NewDisplayCommuteTimezone(stores.settings), services.NewDisplayCommuteRail(app.commute), now)),
		commute: handlers.NewCommuteHandler(app.commute),
	}
}

func newAPIHandler(cfg config.Config, stores repositories, app application, dependencies Dependencies) *handlers.APIHandler {
	recipeAdapter := services.NewRecipeExtractor(dependencies.RecipeClient)
	return handlers.NewAPIHandler(
		userapp.New(stores.users),
		categoryapp.New(stores.categories),
		services.NewCalendarView(stores.settings, app.chores, app.calendar, app.meals, dependencies.Now),
		identityapp.NewTokenAdministration(stores.tokens, services.NewCredentialSecret, repository.HashToken),
		app.household,
		app.chores,
		app.meals,
		recipeapp.NewCatalogue(stores.recipes, stores.recipes, app.meals),
		inventoryapp.New(stores.inventory),
		inventoryapp.NewStockService(stores.inventory),
		recipeapp.New(recipeAdapter, recipeAdapter),
		identityapp.New(services.NewOIDCProvider(cfg.OIDCUserInfoURL, dependencies.OIDCClient), stores.users, stores.tokens, services.NewCredentialSecret, repository.HashToken),
		newDashboard(cfg, app, dependencies.Now),
		cfg.OIDCClientID,
		cfg.OIDCIssuer,
	)
}

func newWorkers(database *sql.DB, stores repositories, app application, dependencies Dependencies) []Worker {
	now, sender := dependencies.Now, dependencies.MessageSender
	reminders := notifications.NewChoreReminderService(app.reminderConfig, services.NewReminderChores(stores.chores), stores.notifications, dependencies.ReminderSender, services.NewReminderPeople(stores.users))
	bins := notifications.NewBinReminderService(app.reminderConfig, stores.notifications, sender)
	goalCheckIns := notifications.NewGoalCheckInService(services.NewGoalCheckIns(app.goals, app.reminderConfig.HouseholdLocation), stores.notifications, sender)
	goalAssignments := notifications.NewGoalAssignmentService(repository.NewGoalAssignmentRepository(database), stores.notifications, sender)
	upkeep := notifications.NewUpkeepReminderService(services.NewUpkeepReminders(app.upkeep, app.reminderConfig.HouseholdLocation), stores.notifications, sender)
	return []Worker{
		{Name: "sending chore reminders", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return reminders.Check(ctx, now()) }},
		{Name: "sending bin reminders", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return bins.Check(ctx, now()) }},
		{Name: "sending goal check-ins", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return goalCheckIns.Check(ctx, now()) }},
		{Name: "sending goal assignments", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return goalAssignments.Check(ctx, now()) }},
		{Name: "sending upkeep reminders", Interval: 30 * time.Second, Timeout: 25 * time.Second, Run: func(ctx context.Context) error { return upkeep.Check(ctx, now()) }},
		{Name: "updating goal periods", Interval: 5 * time.Minute, Run: app.goals.Rollover},
		{Name: "updating overdue chores", Interval: 5 * time.Minute, Run: app.chores.UpdateOverdueChores},
	}
}
