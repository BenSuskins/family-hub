package httpapi

import (
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
)

type calendarEventResponse struct {
	ID, Title, Description, Location string
	StartTime                        time.Time
	EndTime                          *time.Time
	AllDay                           bool
	Color                            string
	CategoryID                       *string
	CreatedByUserID                  string
	CreatedAt, UpdatedAt             time.Time
}
type calendarViewResponse struct {
	Chores       []choreResponse         `json:"chores"`
	Events       []calendarEventResponse `json:"events"`
	Meals        []mealResponse          `json:"meals"`
	Availability map[string]string       `json:"availability"`
}

func mapCalendarView(result calendarapp.ViewResult) calendarViewResponse {
	response := calendarViewResponse{
		Chores: make([]choreResponse, len(result.Chores)),
		Events: make([]calendarEventResponse, len(result.Events)),
		Meals:  make([]mealResponse, len(result.Meals)),
		Availability: map[string]string{
			"events": availabilityStatus(result.EventsError == nil),
			"meals":  availabilityStatus(result.MealsError == nil),
		},
	}
	for i, item := range result.Chores {
		response.Chores[i] = choreResponse(item)
	}
	for i, item := range result.Events {
		response.Events[i] = calendarEventResponse{
			ID:          item.ID,
			Title:       item.Title,
			Description: item.Description,
			Location:    item.Location,
			StartTime:   item.StartTime,
			EndTime:     item.EndTime,
			AllDay:      item.AllDay,
			Color:       item.Color,
		}
	}
	for i, item := range result.Meals {
		response.Meals[i] = mealResponse(item)
	}
	return response
}
