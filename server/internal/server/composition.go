package server

import (
	"context"
	"database/sql"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/features"
	"github.com/bensuskins/family-hub/internal/adapters/googlemaps"
	"github.com/bensuskins/family-hub/internal/adapters/httpapi"
	"github.com/bensuskins/family-hub/internal/adapters/huxley"
	"github.com/bensuskins/family-hub/internal/adapters/ical"
	"github.com/bensuskins/family-hub/internal/adapters/oidc"
	"github.com/bensuskins/family-hub/internal/adapters/openmeteo"
	"github.com/bensuskins/family-hub/internal/adapters/recipeimport"
	"github.com/bensuskins/family-hub/internal/adapters/recurrence"
	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/adapters/storedsettings"
	"github.com/bensuskins/family-hub/internal/adapters/telemetry"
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
	"github.com/google/uuid"
)

type repositories struct {
	users         *sqlite.UserRepository
	categories    *sqlite.CategoryRepository
	chores        *sqlite.ChoreRepository
	assignments   *sqlite.ChoreAssignmentRepository
	series        *sqlite.ChoreSeriesRepository
	tokens        *sqlite.APITokenRepository
	settings      *sqlite.SettingsRepository
	recipes       *sqlite.RecipeRepository
	inventory     *sqlite.InventoryRepository
	calendars     *sqlite.ICalSubscriptionRepository
	notifications *sqlite.NotificationRepository
}

func newRepositories(database *sql.DB) repositories {
	return repositories{
		users:         sqlite.NewUserRepository(database),
		categories:    sqlite.NewCategoryRepository(database),
		chores:        sqlite.NewChoreRepository(database),
		assignments:   sqlite.NewChoreAssignmentRepository(database),
		series:        sqlite.NewChoreSeriesRepository(database),
		tokens:        sqlite.NewAPITokenRepository(database),
		settings:      sqlite.NewSettingsRepository(database),
		recipes:       sqlite.NewRecipeRepository(database),
		inventory:     sqlite.NewInventoryRepository(database),
		calendars:     sqlite.NewICalSubscriptionRepository(database),
		notifications: sqlite.NewNotificationRepository(database),
	}
}

func (d Dependencies) withDefaults() Dependencies {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.ICalClient == nil {
		d.ICalClient = safehttp.NewClient(10 * time.Second)
	}
	if d.RecipeClient == nil {
		d.RecipeClient = safehttp.NewClient(15 * time.Second)
	}
	if d.OIDCClient == nil {
		d.OIDCClient = &http.Client{Timeout: 10 * time.Second}
	}
	if d.RailClient == nil {
		d.RailClient = &http.Client{Timeout: 10 * time.Second}
	}
	if d.ProviderClient == nil {
		d.ProviderClient = safehttp.NewClient(10 * time.Second)
	}
	d.ICalClient = telemetry.Client("calendar_feed", d.ICalClient)
	d.RecipeClient = telemetry.Client("recipe_site", d.RecipeClient)
	d.OIDCClient = telemetry.Client("sign_in", d.OIDCClient)
	d.RailClient = telemetry.Client("rail", d.RailClient)
	return d
}

// application holds the services that more than one handler or worker shares.
type application struct {
	reminderConfig *storedsettings.ReminderConfig
	household      *householdapp.Service
	chores         *choreapp.Service
	meals          *mealapp.Service
	goals          *goalapp.Service
	bins           *binsapp.Service
	calendar       *calendarapp.Service
	commute        *commuteapp.Service
	weather        *weatherapp.Service
	departures     *commuteapp.DepartureService
	upkeep         *upkeepapp.Service
	pushEnabled    bool
}

func newApplication(
	ctx context.Context,
	database *sql.DB,
	cfg config.Config,
	stores repositories,
	dependencies Dependencies,
) application {
	now := dependencies.Now
	reminderConfig := storedsettings.NewReminderConfig(stores.settings)
	pushEnabled := cfg.PushConfigured() || dependencies.MessageSender != nil
	calendar := calendarapp.New(ctx, stores.calendars, ical.NewFeed(dependencies.ICalClient), now)
	driving := newDriving(dependencies.ProviderClient, cfg.GoogleMapsAPIKey)
	return application{
		reminderConfig: reminderConfig,
		household:      householdapp.New(stores.settings, stores.settings),
		chores: choreapp.New(choreapp.Dependencies{
			Chores:          stores.chores,
			Assignments:     stores.assignments,
			Users:           stores.users,
			Series:          stores.series,
			ParseRecurrence: recurrence.Parse,
			NewID:           uuid.NewString,
			Now:             now,
			Timezone:        storedsettings.ChoreTimezone(stores.settings),
		}),
		meals: mealapp.New(sqlite.NewMealPlanRepository(database)),
		goals: goalapp.New(
			sqlite.NewGoalRepository(database),
			reminderConfig.HouseholdLocation,
			uuid.NewString,
			now,
		),
		bins: binsapp.New(
			storedsettings.NewBinSchedule(stores.settings),
			ical.BinCalendarParser{},
			pushEnabled,
			now,
		),
		calendar: calendar,
		commute: commuteapp.New(
			huxley.NewClient(cfg.HuxleyBaseURL, cfg.HuxleyAccessToken, dependencies.RailClient, now),
			now,
		),
		weather: weatherapp.New(
			openmeteo.NewClient(
				telemetry.Client("weather", dependencies.ProviderClient),
				"https://api.open-meteo.com/v1/forecast",
				now,
			),
			now,
		),
		departures: commuteapp.NewDepartureService(features.NewDepartureCalendar(calendar), driving, now),
		upkeep: upkeepapp.New(
			sqlite.NewUpkeepRepository(database),
			reminderConfig.HouseholdLocation,
			uuid.NewString,
			now,
		),
		pushEnabled: pushEnabled,
	}
}

func newDriving(client *http.Client, key string) *googlemaps.Driving {
	return googlemaps.NewDriving(
		telemetry.Client("driving", client),
		key,
		"https://maps.googleapis.com/maps/api/geocode/json",
		"https://routes.googleapis.com/directions/v2:computeRoutes",
	)
}

func newDashboard(cfg config.Config, app application, now func() time.Time) *dashboardapp.Service {
	sources := dashboardapp.Sources{
		Home: app.household, Bins: features.NewDashboardBins(app.bins),
		Chores: features.NewDashboardChores(app.chores), Meals: features.NewDashboardMeals(app.meals),
		Calendar: features.DashboardCalendar{Calendar: app.calendar}, Weather: app.weather,
	}
	if cfg.GoogleMapsAPIKey != "" {
		sources.Departures = app.departures
	}
	return dashboardapp.New(sources, now)
}

func newEndpoints(
	database *sql.DB,
	cfg config.Config,
	stores repositories,
	app application,
	dependencies Dependencies,
) endpoints {
	now := dependencies.Now
	sender := dependencies.MessageSender
	pairingStore := sqlite.NewDisplayPairingRepository(database)
	displaySettings := displayapp.NewSettings(pairingStore)
	images := httpapi.NewImageHandler(stores.recipes)
	return endpoints{
		api: newAPIHandler(cfg, stores, app, dependencies),
		household: httpapi.NewHouseholdHandler(
			app.household,
			app.weather,
			app.departures,
			shoppingapp.New(sqlite.NewShoppingRepository(database, sqlite.NewShoppingInventory), uuid.NewString, now),
		),
		reminders: httpapi.NewChoreReminderHandler(
			notifications.NewReminderManagement(app.reminderConfig, stores.notifications, credentials.Hash),
			app.pushEnabled,
		),
		bins: httpapi.NewBinCollectionsHandler(app.bins),
		broadcasts: httpapi.NewBroadcastHandler(
			notifications.NewBroadcastService(
				sqlite.NewBroadcastRepository(database),
				stores.notifications,
				sender,
			),
			sender != nil,
			now,
		),
		backups:   httpapi.NewBackupHandler(sqlite.NewBackupStore(database, cfg.DatabasePath)),
		goals:     httpapi.NewGoalHandler(app.goals, app.pushEnabled),
		bills:     httpapi.NewBillHandler(billapp.New(sqlite.NewBillRepository(database), uuid.NewString)),
		upkeep:    httpapi.NewUpkeepHandler(app.upkeep, app.pushEnabled),
		profiles:  httpapi.NewProfileHandler(stores.users),
		images:    images,
		cookPages: newCookPageHandler(stores, app, images, now),
		calendars: httpapi.NewCalendarSubscriptionsHandler(
			calendarapp.NewSubscriptions(stores.calendars, app.calendar, uuid.NewString),
		),
		scratchpad: httpapi.NewScratchpadHandler(scratchapp.New(sqlite.NewScratchpadRepository(database))),
		displays: httpapi.NewDisplayPairingHandler(
			displaySettings,
			displayapp.NewPairing(pairingStore, credentials.NewSecret, credentials.Hash, uuid.NewString, now),
		),
		displayCommute: httpapi.NewDisplayCommuteHandler(commuteapp.NewDisplayCommute(
			features.NewDisplayCommutePreferences(
				displaySettings,
			),
			storedsettings.NewDisplayCommuteTimezone(stores.settings),
			features.NewDisplayCommuteRail(app.commute),
			now,
		)),
		commute: httpapi.NewCommuteHandler(app.commute),
	}
}

func newCookPageHandler(
	stores repositories,
	app application,
	images *httpapi.ImageHandler,
	now func() time.Time,
) *httpapi.CookPageHandler {
	return httpapi.NewCookPageHandler(
		recipeapp.NewCatalogue(stores.recipes, stores.recipes, app.meals),
		images,
		recipeapp.NewCookLinks(credentials.NewSigner(), now),
	)
}

func newAPIHandler(
	cfg config.Config,
	stores repositories,
	app application,
	dependencies Dependencies,
) *httpapi.APIHandler {
	recipeAdapter := recipeimport.NewExtractor(dependencies.RecipeClient)
	return httpapi.NewAPIHandler(httpapi.APIDependencies{
		Users:      userapp.New(stores.users),
		Categories: categoryapp.New(stores.categories),
		CalendarView: features.NewCalendarView(
			storedsettings.NewCalendarLocation(stores.settings),
			app.chores,
			app.calendar,
			app.meals,
			dependencies.Now,
		),
		Tokens:          identityapp.NewTokenAdministration(stores.tokens, credentials.NewSecret, credentials.Hash),
		GeneralSettings: app.household,
		Chores:          app.chores,
		Meals:           app.meals,
		Recipes:         recipeapp.NewCatalogue(stores.recipes, stores.recipes, app.meals),
		Inventory:       inventoryapp.New(stores.inventory),
		Stock:           inventoryapp.NewStockService(stores.inventory),
		RecipeExtractor: recipeapp.New(recipeAdapter, recipeAdapter),
		Identity: identityapp.New(
			oidc.NewProvider(cfg.OIDCUserInfoURL, dependencies.OIDCClient),
			stores.users,
			stores.tokens,
			credentials.NewSecret,
			credentials.Hash,
		),
		Dashboard:  newDashboard(cfg, app, dependencies.Now),
		ClientID:   cfg.OIDCClientID,
		OIDCIssuer: cfg.OIDCIssuer,
	})
}

func newWorkers(database *sql.DB, stores repositories, app application, dependencies Dependencies) []Worker {
	now, sender := dependencies.Now, dependencies.MessageSender
	reminders := notifications.NewChoreReminderService(
		app.reminderConfig,
		features.NewReminderChores(stores.chores),
		stores.notifications,
		dependencies.ReminderSender,
		features.NewReminderPeople(stores.users),
	)
	bins := notifications.NewBinReminderService(app.reminderConfig, stores.notifications, sender)
	goalCheckIns := notifications.NewGoalCheckInService(
		features.NewGoalCheckIns(app.goals, app.reminderConfig.HouseholdLocation),
		stores.notifications,
		sender,
	)
	goalAssignments := notifications.NewGoalAssignmentService(
		sqlite.NewGoalAssignmentRepository(database),
		stores.notifications,
		sender,
	)
	upkeep := notifications.NewUpkeepReminderService(
		features.NewUpkeepReminders(app.upkeep, app.reminderConfig.HouseholdLocation),
		stores.notifications,
		sender,
	)
	return []Worker{
		{
			Name:     "chore_reminders",
			Interval: 30 * time.Second,
			Timeout:  25 * time.Second,
			Run:      func(ctx context.Context) error { return reminders.Check(ctx, now()) },
		},
		{
			Name:     "bin_reminders",
			Interval: 30 * time.Second,
			Timeout:  25 * time.Second,
			Run:      func(ctx context.Context) error { return bins.Check(ctx, now()) },
		},
		{
			Name:     "goal_check_ins",
			Interval: 30 * time.Second,
			Timeout:  25 * time.Second,
			Run:      func(ctx context.Context) error { return goalCheckIns.Check(ctx, now()) },
		},
		{
			Name:     "goal_assignments",
			Interval: 30 * time.Second,
			Timeout:  25 * time.Second,
			Run:      func(ctx context.Context) error { return goalAssignments.Check(ctx, now()) },
		},
		{
			Name:     "upkeep_reminders",
			Interval: 30 * time.Second,
			Timeout:  25 * time.Second,
			Run:      func(ctx context.Context) error { return upkeep.Check(ctx, now()) },
		},
		{Name: "goal_periods", Interval: 5 * time.Minute, Run: app.goals.Rollover},
		{Name: "overdue_chores", Interval: 5 * time.Minute, Run: app.chores.UpdateOverdue},
	}
}
