package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
)

type contextKey string

const (
	UserContextKey           contextKey = "user"
	DisplayTokenIDContextKey contextKey = "display_token_id"
)

type Authenticator interface {
	Authenticate(ctx context.Context, secret, scope string) (identityapp.TokenRecord, error)
}

type Users interface {
	Find(ctx context.Context, id string) (userapp.User, error)
}

var errInvalidBearerToken = errors.New("invalid bearer token")

func GetDisplayTokenID(ctx context.Context) string {
	id, _ := ctx.Value(DisplayTokenIDContextKey).(string)
	return id
}

func RequireUser(authenticator Authenticator, users Users) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			secret, found := bearerToken(writer, request)
			if !found {
				return
			}
			user, err := findTokenOwner(request.Context(), secret, authenticator, users)
			if errors.Is(err, errInvalidBearerToken) {
				httpresponse.Error(writer, http.StatusUnauthorized, "invalid bearer token")
				return
			}
			if err != nil {
				writeUnavailable(writer, request, "API authentication lookup failed", err)
				return
			}

			ctx := context.WithValue(request.Context(), UserContextKey, user)
			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}

// bearerToken writes the response itself when the request has no bearer token.
func bearerToken(writer http.ResponseWriter, request *http.Request) (string, bool) {
	secret, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !found {
		httpresponse.Error(writer, http.StatusUnauthorized, "missing bearer token")
	}
	return secret, found
}

func writeUnavailable(writer http.ResponseWriter, request *http.Request, message string, err error) {
	slog.Error(message, "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusInternalServerError, "error", err)
	httpresponse.Error(writer, http.StatusInternalServerError, "authentication unavailable")
}

func findTokenOwner(ctx context.Context, secret string, authenticator Authenticator, users Users) (userapp.User, error) {
	token, err := authenticator.Authenticate(ctx, secret, identityapp.TokenScopeAPI)
	if errors.Is(err, identityapp.ErrTokenRejected) {
		return userapp.User{}, errInvalidBearerToken
	}
	if err != nil {
		return userapp.User{}, err
	}
	user, err := users.Find(ctx, token.CreatedByUserID)
	if errors.Is(err, userapp.ErrNotFound) {
		return userapp.User{}, errInvalidBearerToken
	}
	if err != nil {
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
