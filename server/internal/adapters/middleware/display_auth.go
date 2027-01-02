package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
)

func RequireDisplay(authenticator Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			secret, found := bearerToken(writer, request)
			if !found {
				return
			}
			token, err := authenticator.Authenticate(request.Context(), secret, identityapp.TokenScopeDisplay)
			if errors.Is(err, identityapp.ErrTokenRejected) {
				httpresponse.Refuse(writer, request, http.StatusUnauthorized, "invalid display credential")
				return
			}
			if err != nil {
				writeUnavailable(writer, request, "display authentication lookup failed", err)
				return
			}
			// Display credentials belong to the paired household device. They must
			// remain valid when the member who approved pairing leaves the household.
			ctx := context.WithValue(request.Context(), DisplayTokenIDContextKey, token.ID)
			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}
