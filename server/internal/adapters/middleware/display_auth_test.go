package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestDisplayTokenCannotUseMemberRoutes(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(ctx, userapp.User{OIDCSubject: "display-auth", Email: "display-auth@example.com", Name: "Display", Role: userapp.RoleMember})
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}
	tokens := sqlite.NewAPITokenRepository(database)
	if _, err := tokens.Create(ctx, identityapp.TokenRecord{Name: "display", TokenHash: credentials.Hash("display-token"), Scope: identityapp.TokenScopeDisplay, CreatedByUserID: user.ID}); err != nil {
		t.Fatalf("creating display token: %v", err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM users WHERE id=?`, user.ID); err != nil {
		t.Fatalf("deleting pairing admin: %v", err)
	}
	authenticator := identityapp.NewAuthenticator(tokens, credentials.Hash, time.Now)
	displayHandler := middleware.RequireDisplay(authenticator)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) }))
	memberHandler := middleware.RequireUser(authenticator, users)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusOK) }))
	for _, test := range []struct {
		name    string
		handler http.Handler
		want    int
	}{{"display route", displayHandler, http.StatusOK}, {"member route", memberHandler, http.StatusUnauthorized}} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/test", nil)
			request.Header.Set("Authorization", "Bearer display-token")
			response := httptest.NewRecorder()
			test.handler.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("want %d, got %d", test.want, response.Code)
			}
		})
	}
}
