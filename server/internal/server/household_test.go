package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestHouseholdRoutesRequireAuthenticationAndAdmin(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	tokens := sqlite.NewAPITokenRepository(database)
	user, err := users.Create(context.Background(), userapp.User{OIDCSubject: "member", Email: "member@example.com", Name: "Member", Role: userapp.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.Create(context.Background(), identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("member-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID}); err != nil {
		t.Fatal(err)
	}
	server := New(database, config.Config{}, nil)
	for _, path := range []string{"/api/home-info", "/api/weather", "/api/departures", "/api/shopping"} {
		for _, token := range []string{"invalid", "member-token"} {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			server.router.ServeHTTP(response, request)
			expected := 200
			if token == "invalid" {
				expected = 401
			}
			if response.Code != expected {
				t.Fatalf("%s with %s: %d %s", path, token, response.Code, response.Body.String())
			}
		}
	}
	request := httptest.NewRequest(http.MethodPatch, "/api/home-info", strings.NewReader(`{"arrivalMarginMinutes":20}`))
	request.Header.Set("Authorization", "Bearer member-token")
	response := httptest.NewRecorder()
	server.router.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatalf("member changed home settings: %d", response.Code)
	}
}
