package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	shoppingapp "github.com/bensuskins/family-hub/internal/application/shopping"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	weatherapp "github.com/bensuskins/family-hub/internal/application/weather"
	householddomain "github.com/bensuskins/family-hub/internal/domain/household"
)

type WeatherProvider interface {
	Forecast(context.Context, weatherapp.Location) (weatherapp.Forecast, error)
}
type DepartureProvider interface {
	Departures(context.Context, commuteapp.Home) (commuteapp.Departures, error)
}

type HouseholdHandler struct {
	home       *householdapp.Service
	weather    WeatherProvider
	departures DepartureProvider
	shopping   *shoppingapp.Service
}

func NewHouseholdHandler(home *householdapp.Service, weather WeatherProvider, departures DepartureProvider, shopping *shoppingapp.Service) *HouseholdHandler {
	return &HouseholdHandler{home: home, weather: weather, departures: departures, shopping: shopping}
}

func (handler *HouseholdHandler) HomeInfo(writer http.ResponseWriter, request *http.Request) {
	home, err := handler.home.Home(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load home information", err)
		return
	}
	familyName := handler.home.FamilyName(request.Context())
	writeJSON(writer, http.StatusOK, map[string]any{
		"latitude":             home.Latitude,
		"longitude":            home.Longitude,
		"timezone":             home.Timezone,
		"arrivalMarginMinutes": home.ArrivalMarginMinutes,
		"familyName":           familyName,
	})
}

func (handler *HouseholdHandler) UpdateHomeInfo(writer http.ResponseWriter, request *http.Request) {
	if middleware.GetUser(request.Context()).Role != userapp.RoleAdmin {
		writeJSONError(writer, http.StatusForbidden, "admin access required")
		return
	}
	home, err := handler.home.Home(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load home information", err)
		return
	}
	body := homeResponseFor(home)
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	updated, err := handler.home.SaveHome(request.Context(), body.home())
	if err != nil {
		if errors.Is(err, householddomain.ErrInvalidLocation) || errors.Is(err, householddomain.ErrInvalidTimezone) {
			writeJSONError(writer, http.StatusBadRequest, err.Error())
			return
		}
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to save home information", err)
		return
	}
	writeJSON(writer, http.StatusOK, homeResponseFor(updated))
}

func (handler *HouseholdHandler) Weather(writer http.ResponseWriter, request *http.Request) {
	home, err := handler.home.Home(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load home information", err)
		return
	}
	if home.Latitude == nil || home.Longitude == nil {
		writeJSON(writer, http.StatusOK, weatherResponseFor(weatherapp.Forecast{Status: "setup_required", Hours: []weatherapp.Hour{}, Advice: []string{}}))
		return
	}
	if handler.weather == nil {
		slog.Error("weather service unavailable", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusServiceUnavailable, "reason", "weather_provider_not_configured")
		writeJSONError(writer, http.StatusServiceUnavailable, "weather unavailable")
		return
	}
	weather, err := handler.weather.Forecast(request.Context(), weatherapp.Location{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone})
	if err != nil {
		observability.RecordDependencyFailure(request, "weather")
		writeAPIError(writer, request, http.StatusBadGateway, "weather unavailable", err)
		return
	}
	writeJSON(writer, http.StatusOK, weatherResponseFor(weather))
}

func (handler *HouseholdHandler) Departures(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	home, err := handler.home.Home(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load home information", err)
		return
	}
	if home.Latitude == nil || home.Longitude == nil {
		slog.Info("departure estimates unavailable", "reason", "home_location_not_configured", "latitude_configured", home.Latitude != nil, "longitude_configured", home.Longitude != nil)
		writeJSON(writer, http.StatusOK, departureResponseFor(commuteapp.Departures{Status: "setup_required", Items: []commuteapp.Departure{}}))
		return
	}
	if handler.departures == nil {
		slog.Error("departure estimates unavailable", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusServiceUnavailable, "reason", "departure_service_not_configured")
		writeJSONError(writer, http.StatusServiceUnavailable, "departures unavailable")
		return
	}
	departures, err := handler.departures.Departures(request.Context(), commuteapp.Home{Latitude: home.Latitude, Longitude: home.Longitude, Timezone: home.Timezone, ArrivalMarginMinutes: home.ArrivalMarginMinutes})
	if err != nil {
		observability.RecordDependencyFailure(request, "departures")
		writeAPIError(writer, request, http.StatusBadGateway, "departures unavailable", err)
		return
	}
	writeJSON(writer, http.StatusOK, departureResponseFor(departures))
}

type homeResponse struct {
	Latitude             *float64 `json:"latitude"`
	Longitude            *float64 `json:"longitude"`
	Timezone             string   `json:"timezone"`
	ArrivalMarginMinutes int      `json:"arrivalMarginMinutes"`
}

func homeResponseFor(home householddomain.Home) homeResponse {
	return homeResponse{home.Latitude, home.Longitude, home.Timezone, home.ArrivalMarginMinutes}
}

func (response homeResponse) home() householddomain.Home {
	return householddomain.Home{Latitude: response.Latitude, Longitude: response.Longitude, Timezone: response.Timezone, ArrivalMarginMinutes: response.ArrivalMarginMinutes}
}
