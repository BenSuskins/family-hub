package httpapi

import commuteapp "github.com/bensuskins/family-hub/internal/application/commute"

func railBoardResponseFor(board commuteapp.Board) displayBoardResponse {
	result := displayBoardResponse{
		Origin:      displayStationResponse{Code: board.Origin.Code},
		Destination: displayStationResponse{Code: board.Destination.Code},
		GeneratedAt: board.GeneratedAt,
		FetchedAt:   board.FetchedAt,
		Timezone:    board.Timezone,
	}
	if board.Trains != nil {
		result.Trains = make([]displayTrainResponse, len(board.Trains))
		for index, train := range board.Trains {
			result.Trains[index] = displayTrainResponse{
				train.ServiceID,
				train.Operator,
				train.Platform,
				train.Status,
				train.ScheduledDeparture,
				train.ExpectedDeparture,
				train.ScheduledArrival,
				train.ExpectedArrival,
				train.CancellationReason,
				train.DelayReason,
			}
		}
	}
	return result
}
