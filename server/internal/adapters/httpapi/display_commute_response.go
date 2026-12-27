package httpapi

import displayapp "github.com/bensuskins/family-hub/internal/application/displays"

type displayScheduleResponse struct {
	Enabled  bool   `json:"enabled"`
	Weekdays []int  `json:"weekdays"`
	Start    string `json:"start"`
	End      string `json:"end"`
}
type displayCommuteResponse struct {
	ToWork          displayScheduleResponse `json:"toWork"`
	ToHome          displayScheduleResponse `json:"toHome"`
	HomeStationCode string                  `json:"homeStationCode"`
	WorkStationCode string                  `json:"workStationCode"`
	TrainCount      int                     `json:"trainCount"`
}

func displayCommuteResponseFor(value displayapp.CommutePreferences) displayCommuteResponse {
	schedule := func(value displayapp.CommuteSchedule) displayScheduleResponse {
		return displayScheduleResponse{value.Enabled, value.Weekdays, value.Start, value.End}
	}
	return displayCommuteResponse{
		schedule(value.ToWork),
		schedule(value.ToHome),
		value.HomeStationCode,
		value.WorkStationCode,
		value.TrainCount,
	}
}

func (d displayCommuteResponse) value() displayapp.CommutePreferences {
	schedule := func(value displayScheduleResponse) displayapp.CommuteSchedule {
		return displayapp.CommuteSchedule{
			Enabled:  value.Enabled,
			Weekdays: value.Weekdays,
			Start:    value.Start,
			End:      value.End,
		}
	}
	return displayapp.CommutePreferences{
		ToWork:          schedule(d.ToWork),
		ToHome:          schedule(d.ToHome),
		HomeStationCode: d.HomeStationCode,
		WorkStationCode: d.WorkStationCode,
		TrainCount:      d.TrainCount,
	}
}
