package sqlite

import (
	"encoding/json"

	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
)

type displayScheduleRecord struct {
	Enabled  bool   `json:"enabled"`
	Weekdays []int  `json:"weekdays"`
	Start    string `json:"start"`
	End      string `json:"end"`
}
type displayCommuteRecord struct {
	ToWork          displayScheduleRecord `json:"toWork"`
	ToHome          displayScheduleRecord `json:"toHome"`
	HomeStationCode string                `json:"homeStationCode"`
	WorkStationCode string                `json:"workStationCode"`
	TrainCount      int                   `json:"trainCount"`
}

func defaultDisplayCommuteRecord() displayCommuteRecord {
	return displayCommuteRecord{
		ToWork:     displayScheduleRecord{Weekdays: []int{2, 3, 4, 5, 6}, Start: "06:30", End: "09:30"},
		ToHome:     displayScheduleRecord{Weekdays: []int{2, 3, 4, 5, 6}, Start: "16:00", End: "19:30"},
		TrainCount: 3,
	}
}

func commuteRecordFor(value displayapp.CommutePreferences) displayCommuteRecord {
	schedule := func(value displayapp.CommuteSchedule) displayScheduleRecord {
		return displayScheduleRecord{value.Enabled, value.Weekdays, value.Start, value.End}
	}
	return displayCommuteRecord{
		schedule(value.ToWork),
		schedule(value.ToHome),
		value.HomeStationCode,
		value.WorkStationCode,
		value.TrainCount,
	}
}

func decodeDisplayCommute(value string) (displayapp.CommutePreferences, error) {
	var record displayCommuteRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return displayapp.CommutePreferences{}, err
	}
	schedule := func(value displayScheduleRecord) displayapp.CommuteSchedule {
		return displayapp.CommuteSchedule{
			Enabled:  value.Enabled,
			Weekdays: value.Weekdays,
			Start:    value.Start,
			End:      value.End,
		}
	}
	return displayapp.CommutePreferences{
		ToWork:          schedule(record.ToWork),
		ToHome:          schedule(record.ToHome),
		HomeStationCode: record.HomeStationCode,
		WorkStationCode: record.WorkStationCode,
		TrainCount:      record.TrainCount,
	}, nil
}
