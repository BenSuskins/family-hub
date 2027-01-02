package httpresponse

import (
	"log/slog"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/telemetry"
)

// Refuse answers a failed sign-in or a refused permission, and logs the reason.
func Refuse(writer http.ResponseWriter, request *http.Request, status int, reason string) {
	telemetry.Refused(request.Context(), reason)
	Error(writer, status, reason)
}

// LogFailure logs what went wrong, with the request it belongs to and the status that was sent.
// It is a warning when the caller was at fault.
// Details are pairs of keys and values, as in slog.
func LogFailure(request *http.Request, status int, operation string, details ...any) {
	fields := []any{
		"operation", operation,
		"method", request.Method,
		"route", telemetry.RoutePattern(request),
		"status", status,
	}
	level := slog.LevelError
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		level = slog.LevelWarn
	}
	slog.Log(request.Context(), level, "operation failed", append(fields, details...)...)
}
