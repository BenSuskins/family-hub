package httpresponse

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

func Error(writer http.ResponseWriter, status int, message string) {
	JSON(writer, status, map[string]string{"error": message})
}

func JSON(writer http.ResponseWriter, status int, data any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(data); err != nil {
		logInterrupted(err)
	}
}

// Write sends a complete body. The status is already committed, so a failure is only logged.
func Write(writer http.ResponseWriter, body []byte) {
	if _, err := writer.Write(body); err != nil {
		logInterrupted(err)
	}
}

func logInterrupted(err error) {
	slog.Debug("response interrupted", "error", err)
}
