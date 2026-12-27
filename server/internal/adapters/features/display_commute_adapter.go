package features

import (
	"context"

	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
)

type DisplayCommutePreferences struct{ settings *displayapp.Settings }

func NewDisplayCommutePreferences(settings *displayapp.Settings) *DisplayCommutePreferences {
	return &DisplayCommutePreferences{settings}
}

func (d *DisplayCommutePreferences) Preferences(
	ctx context.Context,
	token string,
) (commuteapp.DisplayPreferences, error) {
	display, err := d.settings.FindByTokenID(ctx, token)
	if err != nil {
		return commuteapp.DisplayPreferences{}, err
	}
	preferences := display.CommutePreferences
	convert := func(s displayapp.CommuteSchedule) commuteapp.DisplaySchedule {
		return commuteapp.DisplaySchedule{
			Enabled:  s.Enabled,
			Weekdays: append([]int(nil), s.Weekdays...),
			Start:    s.Start,
			End:      s.End,
		}
	}
	return commuteapp.DisplayPreferences{
		Home:   preferences.HomeStationCode,
		Work:   preferences.WorkStationCode,
		Count:  preferences.TrainCount,
		ToWork: convert(preferences.ToWork),
		ToHome: convert(preferences.ToHome),
	}, nil
}

type DisplayCommuteRail struct{ service *commuteapp.Service }

func NewDisplayCommuteRail(service *commuteapp.Service) *DisplayCommuteRail {
	return &DisplayCommuteRail{service}
}

func (d *DisplayCommuteRail) Fetch(
	ctx context.Context,
	origin, destination string,
	count int,
) (commuteapp.DisplayBoard, error) {
	board, err := d.service.FetchTrains(ctx, origin, destination, count)
	if err != nil {
		return commuteapp.DisplayBoard{}, err
	}
	result := commuteapp.DisplayBoard{
		Origin:      board.Origin.Code,
		Destination: board.Destination.Code,
		GeneratedAt: board.GeneratedAt,
		FetchedAt:   board.FetchedAt,
		Timezone:    board.Timezone,
	}
	if board.Trains != nil {
		result.Trains = make([]commuteapp.DisplayTrain, len(board.Trains))
		for index, train := range board.Trains {
			result.Trains[index] = commuteapp.DisplayTrain{
				ServiceID:          train.ServiceID,
				Operator:           train.Operator,
				Platform:           train.Platform,
				Status:             train.Status,
				ScheduledDeparture: train.ScheduledDeparture,
				ExpectedDeparture:  train.ExpectedDeparture,
				ScheduledArrival:   train.ScheduledArrival,
				ExpectedArrival:    train.ExpectedArrival,
				CancellationReason: train.CancellationReason,
				DelayReason:        train.DelayReason,
			}
		}
	}
	return result, nil
}
