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
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/httpresponse"
	"github.com/bensuskins/family-hub/internal/observability"
	"github.com/bensuskins/family-hub/internal/repository"
)

type contextKey string

const (
	UserContextKey           contextKey = "user"
	DisplayTokenIDContextKey contextKey = "display_token_id"
)

type Tokens interface {
	FindByTokenHash(ctx context.Context, hash string) (identityapp.TokenRecord, error)
}

type Users interface {
	Find(ctx context.Context, id string) (userapp.User, error)
}

var errInvalidBearerToken = errors.New("invalid bearer token")

func GetDisplayTokenID(ctx context.Context) string {
	id, _ := ctx.Value(DisplayTokenIDContextKey).(string)
	return id
}

func RequireUser(
	tokens Tokens,
	users Users,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			authHeader := request.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				httpresponse.Error(writer, http.StatusUnauthorized, "missing bearer token")
				return
			}

			user, err := authenticateBearer(request.Context(), authHeader, tokens, users)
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
	tokens Tokens,
	users Users,
) (userapp.User, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")
	tokenHash := repository.HashToken(tokenString)

	token, err := tokens.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userapp.User{}, errInvalidBearerToken
		}
		return userapp.User{}, fmt.Errorf("looking up API token: %w", err)
	}
	if token.Scope != identityapp.TokenScopeAPI {
		return userapp.User{}, errInvalidBearerToken
	}
	if token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now()) {
		return userapp.User{}, errInvalidBearerToken
	}

	user, err := users.Find(ctx, token.CreatedByUserID)
	if err != nil {
		if errors.Is(err, userapp.ErrNotFound) {
			return userapp.User{}, errInvalidBearerToken
		}
		return userapp.User{}, fmt.Errorf("looking up API token owner: %w", err)
	}
	return user, nil
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		user := GetUser(request.Context())
		if user.Role != userapp.RoleAdmin {
			httpresponse.Error(writer, http.StatusForbidden, "admin access required")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func GetUser(ctx context.Context) userapp.User {
	user, _ := ctx.Value(UserContextKey).(userapp.User)
	return user
}
