package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/observability"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
)

func (handler *APIHandler) DashboardStats(writer http.ResponseWriter, request *http.Request) {
	stats, err := handler.dashboard.Stats(request.Context(), request.URL.Query().Get("departures") == "true")
	if err != nil {
		if len(stats.Unavailable) == 0 {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load household dashboard", err)
			return
		}
		slog.WarnContext(request.Context(), "partial dashboard", "sections", stats.Unavailable, "error", err)
	}
	writeJSON(writer, http.StatusOK, mapDashboard(stats))
}

func (handler *APIHandler) ListCalendar(writer http.ResponseWriter, request *http.Request) {
	query := calendarapp.ViewQuery{View: request.URL.Query().Get("view"), Date: request.URL.Query().Get("date"), Month: request.URL.Query().Get("month"), Year: request.URL.Query().Get("year")}
	query.OnFailure = func(source calendarapp.ViewFailureSource, failure error) {
		switch source {
		case calendarapp.ViewFailureLocation:
			message := "loading household timezone for calendar API"
			if errors.Is(failure, calendarapp.ErrViewLocationDecode) {
				message = "decoding household timezone for calendar API"
			}
			slog.Error(message, "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		case calendarapp.ViewFailureEvents:
			observability.RecordDependencyFailure(request, "calendar_feed")
			slog.Error("fetching calendar events for API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		case calendarapp.ViewFailureMeals:
			slog.Error("fetching meals for calendar API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", failure)
		}
	}
	result, err := handler.calendarView.List(request.Context(), query)
	if err != nil {
		switch {
		case errors.Is(err, calendarapp.ErrViewDate):
			writeJSONError(writer, http.StatusBadRequest, "invalid date format, use YYYY-MM-DD")
		case errors.Is(err, calendarapp.ErrViewMonth):
			writeJSONError(writer, http.StatusBadRequest, "invalid month format, use YYYY-MM")
		case errors.Is(err, calendarapp.ErrViewYear):
			writeJSONError(writer, http.StatusBadRequest, "invalid year format, use YYYY")
		case errors.Is(err, calendarapp.ErrViewForecast):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore forecast", err)
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chores", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapCalendarView(result))
}

func availabilityStatus(available bool) string {
	if !available {
		return "unavailable"
	}
	return "available"
}
