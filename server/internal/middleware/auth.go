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

	"github.com/bensuskins/family-hub/internal/httpresponse"
	"github.com/bensuskins/family-hub/internal/models"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/bensuskins/family-hub/internal/repository"
)

type contextKey string

const (
	UserContextKey           contextKey = "user"
	DisplayTokenIDContextKey contextKey = "display_token_id"
)

var errInvalidBearerToken = errors.New("invalid bearer token")

func GetDisplayTokenID(ctx context.Context) string {
	id, _ := ctx.Value(DisplayTokenIDContextKey).(string)
	return id
}

func RequireUser(
	tokenRepo repository.APITokenRepository,
	userRepo repository.UserRepository,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			authHeader := request.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				httpresponse.Error(writer, http.StatusUnauthorized, "missing bearer token")
				return
			}

			user, err := authenticateBearer(request.Context(), authHeader, tokenRepo, userRepo)
			if errors.Is(err, errInvalidBearerToken) {
				httpresponse.Error(writer, http.StatusUnauthorized, "invalid bearer token")
				return
			}
			if err != nil {
				slog.Error("API authentication lookup failed", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusInternalServerError, "error", err)
				httpresponse.Error(writer, http.StatusInternalServerError, "authentication unavailable")
				return
			}

			ctx := context.WithValue(request.Context(), UserContextKey, user)
			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}

func authenticateBearer(
	ctx context.Context,
	authHeader string,
	tokenRepo repository.APITokenRepository,
	userRepo repository.UserRepository,
) (models.User, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	tokenHash := repository.HashToken(tokenString)

	token, err := tokenRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.User{}, errInvalidBearerToken
		}
		return models.User{}, fmt.Errorf("looking up API token: %w", err)
	}
	if token.Scope != models.TokenScopeAPI {
		return models.User{}, errInvalidBearerToken
	}
	if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
		return models.User{}, errInvalidBearerToken
	}

	user, err := userRepo.FindByID(ctx, token.CreatedByUserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.User{}, errInvalidBearerToken
		}
		return models.User{}, fmt.Errorf("looking up API token owner: %w", err)
	}
	return user, nil
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		user := GetUser(request.Context())
		if user.Role != models.RoleAdmin {
			httpresponse.Error(writer, http.StatusForbidden, "admin access required")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func GetUser(ctx context.Context) models.User {
	user, _ := ctx.Value(UserContextKey).(models.User)
	return user
}
