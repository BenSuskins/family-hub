package middleware

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/httpresponse"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/bensuskins/family-hub/internal/repository"
)

func RequireDisplay(tokens Tokens) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			authorization := request.Header.Get("Authorization")
			if !strings.HasPrefix(authorization, "Bearer ") {
				httpresponse.Error(writer, http.StatusUnauthorized, "missing bearer token")
				return
			}
			token, err := tokens.FindByTokenHash(request.Context(), repository.HashToken(strings.TrimPrefix(authorization, "Bearer ")))
			if err != nil {
				if !errors.Is(err, sql.ErrNoRows) {
					slog.Error("display authentication lookup failed", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusInternalServerError, "error", fmt.Errorf("looking up display credential: %w", err))
					httpresponse.Error(writer, http.StatusInternalServerError, "authentication unavailable")
					return
				}
				httpresponse.Error(writer, http.StatusUnauthorized, "invalid display credential")
				return
			}
			if token.Scope != identityapp.TokenScopeDisplay || (token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now())) {
				httpresponse.Error(writer, http.StatusUnauthorized, "invalid display credential")
				return
			}
			// Display credentials belong to the paired household device. They must
			// remain valid when the member who approved pairing leaves the household.
			ctx := context.WithValue(request.Context(), DisplayTokenIDContextKey, token.ID)
			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}
