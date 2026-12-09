package calendar

import "time"

type Event struct {
	ID          string
	Title       string
	Description string
	Location    string
	StartTime   time.Time
	EndTime     *time.Time
	AllDay      bool
	Color       string
}

type Subscription struct {
	ID            string
	Name          string
	URL           string
	Color         string
	CachedData    *string
	LastFetchedAt *time.Time
	CreatedAt     time.Time
}
