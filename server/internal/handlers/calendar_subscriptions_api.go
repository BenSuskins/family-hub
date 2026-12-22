package handlers

import (
	"errors"
	"net/http"
	"time"

	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/bensuskins/family-hub/internal/services"
	"github.com/go-chi/chi/v5"
)

type CalendarSubscriptionsAPIHandler struct{ service *calendarapp.Subscriptions }

type CalendarSubscriptionResponse struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	URL           string     `json:"url"`
	Color         string     `json:"color"`
	LastFetchedAt *time.Time `json:"lastFetchedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type calendarSubscriptionRequest struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Color string `json:"color"`
}

func NewCalendarSubscriptionsAPIHandler(service *calendarapp.Subscriptions) *CalendarSubscriptionsAPIHandler {
	return &CalendarSubscriptionsAPIHandler{service: service}
}

func (handler *CalendarSubscriptionsAPIHandler) List(writer http.ResponseWriter, request *http.Request) {
	subscriptions, err := handler.service.List(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load calendars", err)
		return
	}
	responses := make([]CalendarSubscriptionResponse, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		responses = append(responses, calendarSubscriptionResponse(subscription))
	}
	writeJSON(writer, http.StatusOK, responses)
}

func (handler *CalendarSubscriptionsAPIHandler) Create(writer http.ResponseWriter, request *http.Request) {
	var body calendarSubscriptionRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" || body.URL == "" {
		writeJSONError(writer, http.StatusBadRequest, "name and url are required")
		return
	}
	if err := services.ValidateExternalURL(request.Context(), body.URL); err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid calendar URL")
		return
	}
	if body.Color == "" {
		body.Color = "indigo"
	}
	if !isValidSubscriptionColor(body.Color) {
		writeJSONError(writer, http.StatusBadRequest, "invalid calendar color")
		return
	}
	created, err := handler.service.Create(request.Context(), body.Name, body.URL, body.Color)
	if err != nil {
		if errors.Is(err, calendarapp.ErrReadCreated) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load created calendar", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to create calendar", err)
		}
		return
	}
	writeJSON(writer, http.StatusCreated, calendarSubscriptionResponse(created))
}

func (handler *CalendarSubscriptionsAPIHandler) UpdateColor(writer http.ResponseWriter, request *http.Request) {
	var body calendarSubscriptionRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if !isValidSubscriptionColor(body.Color) {
		writeJSONError(writer, http.StatusBadRequest, "invalid calendar color")
		return
	}
	subscription, err := handler.service.UpdateColor(request.Context(), chi.URLParam(request, "id"), body.Color)
	if err != nil {
		if errors.Is(err, calendarapp.ErrWrite) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to update calendar color", err)
		} else {
			writeCalendarLookupError(writer, request, err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, calendarSubscriptionResponse(subscription))
}

func (handler *CalendarSubscriptionsAPIHandler) Refresh(writer http.ResponseWriter, request *http.Request) {
	if err := handler.service.Refresh(request.Context(), chi.URLParam(request, "id")); err != nil {
		writeCalendarSubscriptionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *CalendarSubscriptionsAPIHandler) Delete(writer http.ResponseWriter, request *http.Request) {
	if err := handler.service.Delete(request.Context(), chi.URLParam(request, "id")); err != nil {
		if errors.Is(err, calendarapp.ErrWrite) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete calendar", err)
		} else {
			writeCalendarLookupError(writer, request, err)
		}
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func calendarSubscriptionResponse(subscription calendarapp.Subscription) CalendarSubscriptionResponse {
	return CalendarSubscriptionResponse{
		ID: subscription.ID, Name: subscription.Name, URL: subscription.URL,
		Color: subscription.Color, LastFetchedAt: subscription.LastFetchedAt, CreatedAt: subscription.CreatedAt,
	}
}

func isValidSubscriptionColor(color string) bool {
	switch color {
	case "indigo", "violet", "rose", "red", "orange", "amber", "emerald", "teal", "sky", "blue":
		return true
	default:
		return false
	}
}

func writeCalendarSubscriptionError(writer http.ResponseWriter, request *http.Request, err error) {
	if errors.Is(err, calendarapp.ErrNotFound) {
		writeJSONError(writer, http.StatusNotFound, "calendar not found")
		return
	}
	observability.RecordDependencyFailure(request, "calendar_feed")
	writeAPIError(writer, request, http.StatusBadGateway, "calendar request failed", err)
}

func writeCalendarLookupError(writer http.ResponseWriter, request *http.Request, err error) {
	if errors.Is(err, calendarapp.ErrNotFound) {
		writeJSONError(writer, http.StatusNotFound, "calendar not found")
		return
	}
	writeAPIError(writer, request, http.StatusInternalServerError, "failed to load calendar", err)
}
