package handlers

import (
	"encoding/json"
	"testing"
	"time"

	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
)

func TestRailAndDepartureResponsesPreserveJSON(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	identifier := "event"
	platform := "4"
	examples := []struct {
		name  string
		value any
		want  string
	}{
		{"rail", railBoardResponseFor(commuteapp.Board{Origin: commuteapp.Station{Code: "KEL"}, Destination: commuteapp.Station{Code: "LST"}, GeneratedAt: now, FetchedAt: now, Timezone: "UTC", Trains: []commuteapp.Train{{ServiceID: "one", Platform: &platform}}}), `{"origin":{"code":"KEL"},"destination":{"code":"LST"},"generatedAt":"2026-01-01T12:00:00Z","fetchedAt":"2026-01-01T12:00:00Z","timezone":"UTC","trains":[{"serviceId":"one","operator":"","platform":"4","status":"","scheduledDeparture":null,"expectedDeparture":null,"scheduledArrival":null,"expectedArrival":null,"cancellationReason":null,"delayReason":null}]}`},
		{"departures", departureResponseFor(commuteapp.Departures{Status: "ok", SelectedEventID: &identifier, Items: []commuteapp.Departure{{EventID: identifier, Title: "Office", Destination: "Road", StartTime: now, LeaveAt: now, DrivingSeconds: 30, FetchedAt: now}}}), `{"status":"ok","items":[{"eventID":"event","title":"Office","destination":"Road","startTime":"2026-01-01T12:00:00Z","leaveAt":"2026-01-01T12:00:00Z","drivingSeconds":30,"fetchedAt":"2026-01-01T12:00:00Z"}],"selectedEventID":"event"}`},
		{"setup", departureResponseFor(commuteapp.Departures{Status: "setup_required", Items: []commuteapp.Departure{}}), `{"status":"setup_required","items":[],"selectedEventID":null}`},
		{"null rail", railBoardResponseFor(commuteapp.Board{}), `{"origin":{"code":""},"destination":{"code":""},"generatedAt":"0001-01-01T00:00:00Z","fetchedAt":"0001-01-01T00:00:00Z","timezone":"","trains":null}`},
	}
	for _, example := range examples {
		t.Run(example.name, func(t *testing.T) {
			data, err := json.Marshal(example.value)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != example.want {
				t.Fatalf("got %s, want %s", data, example.want)
			}
		})
	}
}
