package httpapi

import (
	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
)

type dashboardBinResponse struct {
	Date string `json:"date"`
	Type string `json:"type"`
	Name string `json:"name"`
}
type dashboardResponse struct {
	Events                 []calendarEventResponse `json:"events"`
	TomorrowEvents         []calendarEventResponse `json:"tomorrow_events"`
	Weather                *weatherResponse        `json:"weather,omitempty"`
	Departures             *departuresResponse     `json:"departures,omitempty"`
	HouseholdDate          string                  `json:"household_date"`
	Timezone               string                  `json:"timezone"`
	Unavailable            []string                `json:"unavailable,omitempty"`
	ChoresDueToday         int                     `json:"chores_due_today"`
	ChoresOverdue          int                     `json:"chores_overdue"`
	ChoresDueTodayList     []choreResponse         `json:"chores_due_today_list"`
	ChoresOverdueList      []choreResponse         `json:"chores_overdue_list"`
	MealsThisWeek          int                     `json:"meals_this_week"`
	TodayMeals             []mealResponse          `json:"today_meals"`
	BinCollectionsTomorrow []dashboardBinResponse  `json:"bin_collections_tomorrow"`
	NextBinCollections     []dashboardBinResponse  `json:"next_bin_collections"`
}

func mapDashboard(stats dashboardapp.Stats) dashboardResponse {
	response := dashboardResponse{
		HouseholdDate: stats.HouseholdDate, Timezone: stats.Timezone, Unavailable: stats.Unavailable,
		ChoresDueToday: len(stats.ChoresToday), ChoresOverdue: len(stats.ChoresOverdue),
		MealsThisWeek:          stats.MealsThisWeek,
		ChoresDueTodayList:     make([]choreResponse, 0, len(stats.ChoresToday)),
		ChoresOverdueList:      make([]choreResponse, 0, len(stats.ChoresOverdue)),
		TodayMeals:             make([]mealResponse, 0, len(stats.TodayMeals)),
		BinCollectionsTomorrow: dashboardBinResponses(stats.BinCollectionsTomorrow),
		NextBinCollections:     dashboardBinResponses(stats.NextBinCollections),
	}
	response.Events = mapDashboardEvents(stats.Events)
	response.TomorrowEvents = mapDashboardEvents(stats.TomorrowEvents)
	if stats.Weather != nil {
		value := weatherResponseFor(*stats.Weather)
		response.Weather = &value
	}
	if stats.Departures != nil {
		value := departureResponseFor(*stats.Departures)
		response.Departures = &value
	}
	for _, item := range stats.ChoresToday {
		response.ChoresDueTodayList = append(response.ChoresDueTodayList, choreResponse(item))
	}
	for _, item := range stats.ChoresOverdue {
		response.ChoresOverdueList = append(response.ChoresOverdueList, choreResponse(item))
	}
	for _, item := range stats.TodayMeals {
		response.TodayMeals = append(response.TodayMeals, mealResponse(item))
	}
	return response
}

func mapDashboardEvents(events []dashboardapp.Event) []calendarEventResponse {
	result := make([]calendarEventResponse, len(events))
	for i, event := range events {
		result[i] = calendarEventResponse(event)
	}
	return result
}

func dashboardBinResponses(collections []dashboardapp.BinCollection) []dashboardBinResponse {
	result := make([]dashboardBinResponse, 0, len(collections))
	for _, item := range collections {
		result = append(result, dashboardBinResponse{item.Date, item.Type, item.Name})
	}
	return result
}
