package middleware

import "net/http"

func BrowserCORS(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			origin := request.Header.Get("Origin")
			if allowedOrigin != "" && origin == allowedOrigin {
				writer.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				writer.Header().Add("Vary", "Origin")
				writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				writer.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				if request.Method == http.MethodOptions {
					writer.WriteHeader(http.StatusNoContent)
					return
				}
			} else if request.Method == http.MethodOptions && origin != "" {
				writer.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(writer, request)
		})
	}
}
