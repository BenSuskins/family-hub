package handlers

import (
	"time"

	householdapp "github.com/bensuskins/family-hub/internal/application/household"

	binsapp "github.com/bensuskins/family-hub/internal/application/bins"
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/services"
)

func testDashboard(handler *APIHandler, settings *repository.SQLiteSettingsRepository) *dashboardapp.Service {
	var home dashboardapp.HomeSource
	var bins dashboardapp.BinSource
	if settings != nil {
		home = householdapp.New(settings, settings)
		bins = services.NewDashboardBins(binsapp.New(services.NewBinScheduleAdapter(settings), services.BinCalendarParser{}, false, time.Now))
	}
	var meals dashboardapp.MealSource
	if handler.mealService != nil {
		meals = services.NewDashboardMeals(handler.mealService)
	}
	return dashboardapp.New(dashboardapp.Sources{Home: home, Bins: bins, Chores: services.NewDashboardChores(handler.choreService), Meals: meals}, time.Now)
}
