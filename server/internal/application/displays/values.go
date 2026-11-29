package displays

type CommuteSchedule struct {
	Enabled    bool
	Weekdays   []int
	Start, End string
}
type CommutePreferences struct {
	ToWork, ToHome                   CommuteSchedule
	HomeStationCode, WorkStationCode string
	TrainCount                       int
}
