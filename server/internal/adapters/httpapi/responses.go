package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
)

const maxJSONRequestBytes int64 = 10 << 20

func writeJSON(writer http.ResponseWriter, status int, data interface{}) {
	httpresponse.JSON(writer, status, data)
}

func writeJSONError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func writeAPIError(writer http.ResponseWriter, request *http.Request, status int, message string, err error) {
	slog.Error("API request failed", "method", request.Method, "route", observability.RoutePattern(request), "status", status, "error", err)
	writeJSONError(writer, status, message)
}

// finishChange answers a change that returns nothing, passing any error to fail.
func finishChange(writer http.ResponseWriter, request *http.Request, err error, fail func(http.ResponseWriter, *http.Request, error)) {
	if err != nil {
		fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func decodeJSONBody(writer http.ResponseWriter, request *http.Request, dest interface{}) bool {
	return decodeJSONBodyWithLimit(writer, request, dest, maxJSONRequestBytes)
}

func decodeJSONBodyWithLimit(writer http.ResponseWriter, request *http.Request, dest interface{}, maximumBytes int64) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximumBytes)
	decoder := json.NewDecoder(request.Body)
	if err := decoder.Decode(dest); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "request body exceeds size limit")
			return false
		}
		writeJSONError(writer, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "request body exceeds size limit")
		} else {
			writeJSONError(writer, http.StatusBadRequest, "invalid JSON body")
		}
		return false
	}
	return true
}
