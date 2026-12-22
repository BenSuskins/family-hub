package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	weatherapp "github.com/bensuskins/family-hub/internal/application/weather"
)

type OpenMeteo struct {
	client   *http.Client
	endpoint string
	now      func() time.Time
}

func NewOpenMeteo(client *http.Client, endpoint string, now func() time.Time) *OpenMeteo {
	return &OpenMeteo{client: client, endpoint: endpoint, now: now}
}

type openMeteoForecast struct {
	Current struct {
		Time        int64    `json:"time"`
		Temperature *float64 `json:"temperature_2m"`
		Code        *int     `json:"weather_code"`
		Wind        *float64 `json:"wind_speed_10m"`
	} `json:"current"`
	Hourly openMeteoHours `json:"hourly"`
	Daily  openMeteoDays  `json:"daily"`
}

type openMeteoHours struct {
	Time        []int64    `json:"time"`
	Temperature []*float64 `json:"temperature_2m"`
	Code        []*int     `json:"weather_code"`
	Rain        []*float64 `json:"precipitation_probability"`
	Wind        []*float64 `json:"wind_speed_10m"`
}

type openMeteoDays struct {
	Time []int64    `json:"time"`
	High []*float64 `json:"temperature_2m_max"`
	Low  []*float64 `json:"temperature_2m_min"`
	Code []*int     `json:"weather_code"`
	Rain []*float64 `json:"precipitation_probability_max"`
}

func (provider *OpenMeteo) Forecast(ctx context.Context, home weatherapp.Location) (weatherapp.Forecast, error) {
	if home.Latitude == nil || home.Longitude == nil {
		return weatherapp.Forecast{}, errors.New("home location missing")
	}
	now := provider.now()
	data, err := provider.fetch(ctx, home)
	if err != nil {
		return weatherapp.Forecast{}, err
	}
	current, err := data.current()
	if err != nil {
		return weatherapp.Forecast{}, err
	}
	days, err := data.Daily.days()
	if err != nil {
		return weatherapp.Forecast{}, err
	}
	if !data.Hourly.complete() {
		return weatherapp.Forecast{}, errors.New("incomplete hourly forecast")
	}
	location, err := time.LoadLocation(home.Timezone)
	if err != nil {
		return weatherapp.Forecast{}, errors.New("invalid household timezone")
	}
	local := now.In(location)
	hourStart := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, location)
	hours, err := data.Hourly.nextDay(hourStart)
	if err != nil {
		return weatherapp.Forecast{}, err
	}
	if len(hours) != 24 || now.Sub(current.Time) > 90*time.Minute || current.Time.After(now.Add(15*time.Minute)) {
		return weatherapp.Forecast{}, errors.New("forecast is out of date")
	}
	return weatherapp.Forecast{
		Status: "ok", FetchedAt: now, Current: current, High: days[0].High, Low: days[0].Low,
		Hours: hours, Days: days, Advice: weatherAdvice(hours, hourStart.Add(6*time.Hour)),
	}, nil
}

func (provider *OpenMeteo) fetch(ctx context.Context, home weatherapp.Location) (openMeteoForecast, error) {
	parameters := url.Values{
		"latitude": {fmt.Sprint(*home.Latitude)}, "longitude": {fmt.Sprint(*home.Longitude)},
		"timezone": {home.Timezone}, "timeformat": {"unixtime"}, "forecast_days": {"7"},
		"current": {"temperature_2m,weather_code,wind_speed_10m"},
		"hourly":  {"temperature_2m,weather_code,precipitation_probability,wind_speed_10m"},
		"daily":   {"temperature_2m_max,temperature_2m_min,weather_code,precipitation_probability_max"},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.endpoint+"?"+parameters.Encode(), nil)
	if err != nil {
		return openMeteoForecast{}, errors.New("invalid weather endpoint")
	}
	var data openMeteoForecast
	err = readProviderJSON(provider.client, request, &data)
	return data, err
}

func (data openMeteoForecast) current() (weatherapp.Hour, error) {
	now := data.Current
	if now.Temperature == nil || now.Code == nil || now.Wind == nil || now.Time == 0 {
		return weatherapp.Hour{}, errors.New("incomplete forecast")
	}
	return weatherapp.Hour{Time: time.Unix(now.Time, 0), Temperature: *now.Temperature, Code: *now.Code, WindSpeed: *now.Wind}, nil
}

func (daily openMeteoDays) days() ([]weatherapp.Day, error) {
	if len(daily.Time) != 7 || len(daily.High) != 7 || len(daily.Low) != 7 || len(daily.Code) != 7 {
		return nil, errors.New("incomplete forecast")
	}
	days := make([]weatherapp.Day, 0, 7)
	for index, timestamp := range daily.Time {
		if daily.High[index] == nil || daily.Low[index] == nil || daily.Code[index] == nil {
			return nil, errors.New("incomplete daily forecast")
		}
		var rainProbability *float64
		if index < len(daily.Rain) {
			rainProbability = daily.Rain[index]
		}
		days = append(days, weatherapp.Day{Date: time.Unix(timestamp, 0), High: *daily.High[index], Low: *daily.Low[index], Code: *daily.Code[index], RainProbability: rainProbability})
	}
	return days, nil
}

func (hourly openMeteoHours) complete() bool {
	count := len(hourly.Time)
	return count > 0 && len(hourly.Temperature) == count && len(hourly.Code) == count && len(hourly.Rain) == count && len(hourly.Wind) == count
}

func (hourly openMeteoHours) nextDay(start time.Time) ([]weatherapp.Hour, error) {
	hours := []weatherapp.Hour{}
	for index, timestamp := range hourly.Time {
		instant := time.Unix(timestamp, 0)
		if instant.Before(start) || !instant.Before(start.Add(24*time.Hour)) {
			continue
		}
		if hourly.Temperature[index] == nil || hourly.Code[index] == nil || hourly.Rain[index] == nil || hourly.Wind[index] == nil {
			return nil, errors.New("missing hourly value")
		}
		hour := weatherapp.Hour{Time: instant, Temperature: *hourly.Temperature[index], Code: *hourly.Code[index], RainProbability: *hourly.Rain[index], WindSpeed: *hourly.Wind[index]}
		if math.IsNaN(hour.Temperature) {
			return nil, errors.New("invalid temperature")
		}
		hours = append(hours, hour)
	}
	return hours, nil
}

// weatherAdvice looks only at the hours before the given time.
func weatherAdvice(hours []weatherapp.Hour, until time.Time) []string {
	precautions := []struct {
		advice string
		needed func(weatherapp.Hour) bool
	}{
		{"Take a raincoat.", func(hour weatherapp.Hour) bool { return hour.RainProbability >= 50 }},
		{"Take a warm layer.", func(hour weatherapp.Hour) bool { return hour.Temperature < 10 }},
		{"Take water and sun protection.", func(hour weatherapp.Hour) bool { return hour.Temperature >= 28 }},
		{"Expect strong winds.", func(hour weatherapp.Hour) bool { return hour.WindSpeed >= 40 }},
	}
	advice := []string{}
	for _, precaution := range precautions {
		if slices.ContainsFunc(hours, func(hour weatherapp.Hour) bool {
			return hour.Time.Before(until) && precaution.needed(hour)
		}) {
			advice = append(advice, precaution.advice)
		}
	}
	if len(advice) == 0 {
		return []string{"No weather precautions for the next six hours."}
	}
	return advice
}

func readProviderJSON(client *http.Client, request *http.Request, target any) error {
	response, err := client.Do(request)
	if err != nil {
		return errors.New("provider request failed")
	}
	defer cleanup.Close(response.Body)
	if response.StatusCode != http.StatusOK {
		return errors.New("provider unavailable")
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2*1024*1024)).Decode(target); err != nil {
		return errors.New("invalid provider response")
	}
	return nil
}
