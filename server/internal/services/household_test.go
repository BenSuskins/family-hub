package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	weatherapp "github.com/bensuskins/family-hub/internal/application/weather"
	householddomain "github.com/bensuskins/family-hub/internal/domain/household"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestWeatherForecastAdviceAndExpiry(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		if !strings.Contains(request.URL.Query().Get("daily"), "weather_code") {
			t.Error("daily weather code must be requested")
		}
		if requests > 1 {
			writer.WriteHeader(503)
			return
		}
		assert.Write(t, writer, weatherFixture(t, time.Unix(1792324800, 0), 24))
	}))
	defer server.Close()
	now := time.Unix(1792324800, 0)
	provider := weatherapp.New(NewOpenMeteo(server.Client(), server.URL, func() time.Time { return now }), func() time.Time { return now })
	latitude, longitude := 51.8, 0.7
	home := householddomain.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"}
	forecast, err := provider.Forecast(context.Background(), weatherapp.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone})
	if err != nil {
		t.Fatal(err)
	}
	if forecast.Current.Temperature != 9 || len(forecast.Hours) != 24 || len(forecast.Advice) != 3 || forecast.Days[0].RainProbability == nil || *forecast.Days[0].RainProbability != 40 {
		t.Fatalf("unexpected forecast: %+v", forecast)
	}
	if _, err := provider.Forecast(context.Background(), weatherapp.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone}); err != nil || requests != 1 {
		t.Fatal("fresh weather must be reused")
	}
	now = now.Add(16 * time.Minute)
	if _, err := provider.Forecast(context.Background(), weatherapp.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone}); err == nil {
		t.Fatal("expired weather must not hide provider failure")
	}
}

type fakeDepartureCalendar struct{ events []commuteapp.Event }

func (calendar fakeDepartureCalendar) FetchForRange(context.Context, time.Time, time.Time) ([]commuteapp.Event, error) {
	return calendar.events, nil
}

type fakeDrivingProvider struct{}

func (fakeDrivingProvider) DrivingSeconds(_ context.Context, _ commuteapp.Home, destination string) (int, error) {
	if destination == "School" {
		return 0, commuteapp.ErrUnresolvedDestination
	}
	return 1200, nil
}

func TestDeparturesSelectStartTimeAndSubtractMargin(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	events := []commuteapp.Event{
		{ID: "all-day", AllDay: true, Location: "10 Main Street", StartTime: now.Add(time.Hour)},
		{ID: "online", Location: "https://zoom.us/meeting", StartTime: now.Add(time.Hour)},
		{ID: "vague", Location: "School", StartTime: now.Add(time.Hour)},
		{ID: "later", Title: "Later", Location: "20 Main Street", StartTime: now.Add(2 * time.Hour)},
		{ID: "next", Title: "Next", Location: "10 Main Street", StartTime: now.Add(90 * time.Minute)},
		{ID: "started", Location: "10 Main Street", StartTime: now.Add(-time.Minute)},
	}
	latitude, longitude := 51.8, 0.7
	service := commuteapp.NewDepartureService(fakeDepartureCalendar{events}, fakeDrivingProvider{}, func() time.Time { return now })
	result, err := service.Departures(context.Background(), commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London", ArrivalMarginMinutes: 10})
	if err != nil {
		t.Fatal(err)
	}
	if result.SelectedEventID == nil || *result.SelectedEventID != "next" || len(result.Items) != 2 {
		t.Fatalf("unexpected departures: %+v", result)
	}
	if !result.Items[0].LeaveAt.Equal(time.Date(2026, 10, 18, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("wrong leave time: %s", result.Items[0].LeaveAt)
	}
}

type googleDrivingContractCase struct {
	name, geocode, route string
	status               int
	seconds              int
	unresolved           bool
}

func TestGoogleDrivingContract(t *testing.T) {
	latitude, longitude := 51.8, 0.7
	home := commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"}
	for _, example := range []googleDrivingContractCase{
		{"valid", `{"status":"OK","results":[{"place_id":"place-one","address_components":[{"types":["street_number"]}]}]}`, `{"routes":[{"duration":"1200.5s"}]}`, 200, 1201, false},
		{"no match", `{"status":"ZERO_RESULTS","results":[]}`, `{}`, 200, 0, true},
		{"ambiguous", `{"status":"OK","results":[{"place_id":"one"},{"place_id":"two"}]}`, `{}`, 200, 0, true},
		{"partial", `{"status":"OK","results":[{"place_id":"one","partial_match":true}]}`, `{}`, 200, 0, true},
		{"vague", `{"status":"OK","results":[{"place_id":"school"}]}`, `{}`, 200, 0, true},
		{"denied", `{"status":"REQUEST_DENIED","error_message":"do-not-expose-key"}`, `{}`, 200, 0, false},
		{"http failure", `{}`, `{}`, 503, 0, false},
		{"malformed", `invalid`, `{}`, 200, 0, false},
		{"missing route", `{"status":"OK","results":[{"place_id":"one","address_components":[{"types":["street_number"]}]}]}`, `{"routes":[]}`, 200, 0, true},
	} {
		t.Run(example.name, func(t *testing.T) { checkGoogleDrivingContract(t, home, example) })
	}
}

func checkGoogleDrivingContract(t *testing.T, home commuteapp.Home, example googleDrivingContractCase) {
	server := httptest.NewServer(googleStub(t, example))
	defer server.Close()
	provider := NewGoogleDriving(server.Client(), "do-not-expose-key", server.URL+"/geocode", server.URL+"/routes")
	seconds, err := provider.DrivingSeconds(context.Background(), home, "10 High Street")
	if example.seconds > 0 {
		if err != nil || seconds != example.seconds {
			t.Fatalf("got %d %v", seconds, err)
		}
		return
	}
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.Is(err, commuteapp.ErrUnresolvedDestination) != example.unresolved {
		t.Fatalf("wrong error: %v", err)
	}
	if strings.Contains(err.Error(), "do-not-expose-key") {
		t.Fatal("credential exposed")
	}
}

func googleStub(t *testing.T, example googleDrivingContractCase) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(example.status)
		if request.URL.Path == "/geocode" {
			assert.Write(t, writer, example.geocode)
			return
		}
		if request.Header.Get("X-Goog-Api-Key") != "do-not-expose-key" || request.Header.Get("X-Goog-FieldMask") != "routes.duration" {
			t.Error("missing route credentials or field mask")
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["travelMode"] != "DRIVE" || body["routingPreference"] != "TRAFFIC_AWARE" {
			t.Error("route must use driving traffic")
		}
		assert.Write(t, writer, example.route)
	})
}

func TestDeparturesRespectLocalDayAcrossClockChanges(t *testing.T) {
	latitude, longitude := 51.8, 0.7
	for _, date := range []string{"2026-03-29T22:30:00Z", "2026-10-25T23:30:00Z"} {
		now, err := time.Parse(time.RFC3339, date)
		if err != nil {
			t.Fatal(err)
		}
		local := assert.Must(time.LoadLocation("Europe/London"))(t)
		day := now.In(local)
		end := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, local)
		events := []commuteapp.Event{{ID: "today", Location: "10 High Street", StartTime: now.Add(10 * time.Minute)}, {ID: "tomorrow", Location: "10 High Street", StartTime: end.Add(time.Minute)}}
		service := commuteapp.NewDepartureService(fakeDepartureCalendar{events}, fakeDrivingProvider{}, func() time.Time { return now })
		result, err := service.Departures(context.Background(), commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"})
		if err != nil || len(result.Items) != 1 || result.Items[0].EventID != "today" {
			t.Fatalf("%s: %+v %v", date, result, err)
		}
	}
}

func weatherFixture(t *testing.T, now time.Time, count int) string {
	times := []int64{}
	temperatures := []int{}
	codes := []int{}
	rain := []int{}
	wind := []int{}
	for index := 0; index < count; index++ {
		times = append(times, now.Add(time.Duration(index)*time.Hour).Unix())
		temperatures = append(temperatures, 9)
		codes = append(codes, 3)
		rain = append(rain, 80)
		wind = append(wind, 42)
	}
	dailyTimes, dailyHigh, dailyLow, dailyCodes, dailyRain := []int64{}, []int{}, []int{}, []int{}, []int{}
	for index := 0; index < 7; index++ {
		dailyTimes = append(dailyTimes, now.AddDate(0, 0, index).Unix())
		dailyHigh = append(dailyHigh, 17)
		dailyLow = append(dailyLow, 8)
		dailyCodes = append(dailyCodes, 3)
		dailyRain = append(dailyRain, 40)
	}
	data := assert.Must(json.Marshal(map[string]any{"current": map[string]any{"time": now.Unix(), "temperature_2m": 9, "weather_code": 3, "wind_speed_10m": 12}, "hourly": map[string]any{"time": times, "temperature_2m": temperatures, "weather_code": codes, "precipitation_probability": rain, "wind_speed_10m": wind}, "daily": map[string]any{"time": dailyTimes, "temperature_2m_max": dailyHigh, "temperature_2m_min": dailyLow, "weather_code": dailyCodes, "precipitation_probability_max": dailyRain}}))(t)
	return string(data)
}

func TestWeatherRejectsShortAndOldForecasts(t *testing.T) {
	now := time.Unix(1792324800, 0)
	for _, body := range []string{weatherFixture(t, now, 2), weatherFixture(t, now.Add(-48*time.Hour), 24), `{"current":null}`} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { assert.Write(t, writer, body) }))
		latitude, longitude := 51.8, 0.7
		provider := NewOpenMeteo(server.Client(), server.URL, func() time.Time { return now })
		if _, err := provider.Forecast(context.Background(), weatherapp.Location{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"}); err == nil {
			t.Error("incomplete forecast must be unavailable")
		}
		server.Close()
	}
}

func TestHouseholdProvidersLive(t *testing.T) {
	if os.Getenv("RUN_HOUSEHOLD_PROVIDER_CHECK") != "1" {
		t.Skip("set RUN_HOUSEHOLD_PROVIDER_CHECK=1 for the public-location provider check")
	}
	latitude, longitude := 51.5074, -0.1278
	home := commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London", ArrivalMarginMinutes: 10}
	client := NewSafeHTTPClient(10 * time.Second)
	weather := NewOpenMeteo(client, "https://api.open-meteo.com/v1/forecast", time.Now)
	forecast, err := weather.Forecast(context.Background(), weatherapp.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone})
	if err != nil {
		t.Fatal(err)
	}
	if len(forecast.Hours) != 24 || len(forecast.Days) != 7 {
		t.Fatalf("live weather must contain 24 hours and 7 days, got %d and %d", len(forecast.Hours), len(forecast.Days))
	}
	if key := os.Getenv("GOOGLE_MAPS_API_KEY"); key != "" {
		provider := NewGoogleDriving(client, key, "https://maps.googleapis.com/maps/api/geocode/json", "https://routes.googleapis.com/directions/v2:computeRoutes")
		seconds, err := provider.DrivingSeconds(context.Background(), home, "10 Downing Street, London SW1A 2AA, UK")
		if err != nil || seconds <= 0 {
			t.Fatalf("live route unavailable: %v", err)
		}
	} else {
		t.Log("Google check skipped: no runtime key")
	}
}
