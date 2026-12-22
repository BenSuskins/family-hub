package handlers

import (
	"time"

	dashboardapp "github.com/bensuskins/family-hub/internal/application/dashboard"
)

type dashboardChoreResponse struct {
	IsForecast                             bool
	ID, Name, Description, CreatedByUserID string
	CategoryID, AssignedToUserID           *string
	LastAssignedIndex                      int
	EligibleAssignees                      []string
	DueDate                                *time.Time
	DueTime                                *string
	RecurrenceType, RecurrenceValue        string
	RecurOnComplete                        bool
	SeriesID                               *string
	RecurrenceUntil                        *time.Time
	RecurrenceCount                        *int
	Status                                 string
	ResolvedAt                             *time.Time
	ResolvedByUserID                       *string
	CompletedAt                            *time.Time
	CompletedByUserID                      *string
	CreatedAt, UpdatedAt                   time.Time
}
type dashboardMealResponse struct {
	Date, MealType               string
	RecipeID                     *string
	Name, Notes, CreatedByUserID string
	CreatedAt, UpdatedAt         time.Time
}
type dashboardBinResponse struct {
	Date string `json:"date"`
	Type string `json:"type"`
	Name string `json:"name"`
}
type dashboardResponse struct {
	Events                 []calendarEventResponse  `json:"events"`
	TomorrowEvents         []calendarEventResponse  `json:"tomorrow_events"`
	Weather                *weatherResponse         `json:"weather,omitempty"`
	Departures             *departuresResponse      `json:"departures,omitempty"`
	HouseholdDate          string                   `json:"household_date"`
	Timezone               string                   `json:"timezone"`
	Unavailable            []string                 `json:"unavailable,omitempty"`
	ChoresDueToday         int                      `json:"chores_due_today"`
	ChoresOverdue          int                      `json:"chores_overdue"`
	ChoresDueTodayList     []dashboardChoreResponse `json:"chores_due_today_list"`
	ChoresOverdueList      []dashboardChoreResponse `json:"chores_overdue_list"`
	MealsThisWeek          int                      `json:"meals_this_week"`
	TodayMeals             []dashboardMealResponse  `json:"today_meals"`
	BinCollectionsTomorrow []dashboardBinResponse   `json:"bin_collections_tomorrow"`
}

func mapDashboard(stats dashboardapp.Stats) dashboardResponse {
	response := dashboardResponse{
		HouseholdDate: stats.HouseholdDate, Timezone: stats.Timezone, Unavailable: stats.Unavailable,
		ChoresDueToday: len(stats.ChoresToday), ChoresOverdue: len(stats.ChoresOverdue),
		MealsThisWeek:          stats.MealsThisWeek,
		ChoresDueTodayList:     make([]dashboardChoreResponse, 0, len(stats.ChoresToday)),
		ChoresOverdueList:      make([]dashboardChoreResponse, 0, len(stats.ChoresOverdue)),
		TodayMeals:             make([]dashboardMealResponse, 0, len(stats.TodayMeals)),
		BinCollectionsTomorrow: make([]dashboardBinResponse, 0, len(stats.BinCollectionsTomorrow)),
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
		response.ChoresDueTodayList = append(response.ChoresDueTodayList, dashboardChoreResponse(item))
	}
	for _, item := range stats.ChoresOverdue {
		response.ChoresOverdueList = append(response.ChoresOverdueList, dashboardChoreResponse(item))
	}
	for _, item := range stats.TodayMeals {
		response.TodayMeals = append(response.TodayMeals, dashboardMealResponse(item))
	}
	for _, item := range stats.BinCollectionsTomorrow {
		response.BinCollectionsTomorrow = append(response.BinCollectionsTomorrow, dashboardBinResponse{item.Date, item.Type, item.Name})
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
