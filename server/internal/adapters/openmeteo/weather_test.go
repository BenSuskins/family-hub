package openmeteo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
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

func TestWeatherLive(t *testing.T) {
	if os.Getenv("RUN_HOUSEHOLD_PROVIDER_CHECK") != "1" {
		t.Skip("set RUN_HOUSEHOLD_PROVIDER_CHECK=1 for the public-location provider check")
	}
	latitude, longitude := 51.5074, -0.1278
	weather := NewOpenMeteo(safehttp.NewClient(10*time.Second), "https://api.open-meteo.com/v1/forecast", time.Now)
	forecast, err := weather.Forecast(context.Background(), weatherapp.Location{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"})
	if err != nil {
		t.Fatal(err)
	}
	if len(forecast.Hours) != 24 || len(forecast.Days) != 7 {
		t.Fatalf("live weather must contain 24 hours and 7 days, got %d and %d", len(forecast.Hours), len(forecast.Days))
	}
}
