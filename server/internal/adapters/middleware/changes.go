package middleware

import (
	"net/http"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// ReportChanges calls changed after a request that saved something.
func ReportChanges(changed func()) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodGet {
				next.ServeHTTP(writer, request)
				return
			}
			response := chimiddleware.NewWrapResponseWriter(writer, request.ProtoMajor)
			next.ServeHTTP(response, request)
			// A handler that writes nothing sends 200.
			if response.Status() < http.StatusMultipleChoices {
				changed()
			}
		})
	}
}
