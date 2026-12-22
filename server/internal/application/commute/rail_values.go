package commute

import "time"

type (
	Station struct{ Code string }
	Board   struct {
		Origin, Destination    Station
		GeneratedAt, FetchedAt time.Time
		Timezone               string
		Trains                 []Train
	}
)

type Train struct {
	ServiceID, Operator                                                                                       string
	Platform                                                                                                  *string
	Status                                                                                                    string
	ScheduledDeparture, ExpectedDeparture, ScheduledArrival, ExpectedArrival, CancellationReason, DelayReason *string
}
