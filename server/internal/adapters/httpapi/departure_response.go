package httpapi

import (
	"time"

	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
)

type departureResponse struct {
	EventID        string    `json:"eventID"`
	Title          string    `json:"title"`
	Destination    string    `json:"destination"`
	StartTime      time.Time `json:"startTime"`
	LeaveAt        time.Time `json:"leaveAt"`
	DrivingSeconds int       `json:"drivingSeconds"`
	FetchedAt      time.Time `json:"fetchedAt"`
}
type departuresResponse struct {
	Status          string              `json:"status"`
	Items           []departureResponse `json:"items"`
	SelectedEventID *string             `json:"selectedEventID"`
}

func departureResponseFor(value commuteapp.Departures) departuresResponse {
	result := departuresResponse{Status: value.Status, SelectedEventID: value.SelectedEventID}
	if value.Items != nil {
		result.Items = make([]departureResponse, len(value.Items))
		for index, item := range value.Items {
			result.Items[index] = departureResponse{
				item.EventID,
				item.Title,
				item.Destination,
				item.StartTime,
				item.LeaveAt,
				item.DrivingSeconds,
				item.FetchedAt,
			}
		}
	}
	return result
}
