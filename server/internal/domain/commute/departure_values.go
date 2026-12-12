package commute

import "time"

type Home struct {
	Latitude, Longitude  *float64
	Timezone             string
	ArrivalMarginMinutes int
}
type Event struct {
	ID, Title, Location string
	StartTime           time.Time
	AllDay              bool
}
type Departure struct {
	EventID, Title, Destination string
	StartTime, LeaveAt          time.Time
	DrivingSeconds              int
	FetchedAt                   time.Time
}
type Departures struct {
	Status          string
	Items           []Departure
	SelectedEventID *string
}
