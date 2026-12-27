package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/oidc"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/go-chi/chi/v5"
)

func TestRequireUser_RejectsNonAPIScopedToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tokenRepo := sqlite.NewAPITokenRepository(database)
	userRepo := sqlite.NewUserRepository(database)
	ctx := context.Background()

	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + time.Now().String(),
		Email:       "scope-test@example.com",
		Name:        "Scope Test User",
		Role:        userapp.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	rawToken := "non-api-scoped-test-token"
	_, err = tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name:            "Stale Token",
		TokenHash:       credentials.Hash(rawToken),
		Scope:           "ical", // legacy value from before scope removal
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating stale-scope token: %v", err)
	}

	apiHandler := &APIHandler{tokens: identityapp.NewTokenAdministration(tokenRepo, credentials.NewSecret, credentials.Hash)}

	router := chi.NewRouter()
	router.Group(func(r chi.Router) {
		r.Use(middleware.RequireUser(identityapp.NewAuthenticator(tokenRepo, credentials.Hash, time.Now), userRepo))
		r.Get("/api/chores", apiHandler.ListChores)
	})

	request := httptest.NewRequest(http.MethodGet, "/api/chores", nil)
	request.Header.Set("Authorization", "Bearer "+rawToken)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 for non-api-scoped token on API route, got %d", recorder.Code)
	}
}

func TestDeleteToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tokenRepo := sqlite.NewAPITokenRepository(database)
	userRepo := sqlite.NewUserRepository(database)
	ctx := context.Background()

	user, err := userRepo.Create(ctx, userapp.User{
		OIDCSubject: "sub-" + time.Now().String(),
		Email:       "test@example.com",
		Name:        "Test User",
		Role:        userapp.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}

	created, err := tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name:            "To Revoke",
		TokenHash:       "hash-revoke",
		CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating token: %v", err)
	}

	handler := &APIHandler{tokens: identityapp.NewTokenAdministration(tokenRepo, credentials.NewSecret, credentials.Hash)}

	router := chi.NewRouter()
	router.Delete("/api/tokens/{id}", handler.DeleteToken)

	request := httptest.NewRequest(http.MethodDelete, "/api/tokens/"+created.ID, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	tokens, err := tokenRepo.FindAll(ctx)
	if err != nil {
		t.Fatalf("listing tokens after delete: %v", err)
	}
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens after revoke, got %d", len(tokens))
	}
}

func TestExchangeTokenForWebDoesNotRevokeIOSToken(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	userRepo := sqlite.NewUserRepository(database)
	tokenRepo := sqlite.NewAPITokenRepository(database)
	user, err := userRepo.Create(context.Background(), userapp.User{OIDCSubject: "web-login-subject", Email: "web@example.com", Name: "Web User", Role: userapp.RoleAdmin})
	if err != nil {
		t.Fatalf("creating user: %v", err)
	}
	existing, err := tokenRepo.Create(context.Background(), identityapp.TokenRecord{Name: "iOS App", TokenHash: credentials.Hash("ios-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	if err != nil {
		t.Fatalf("creating iOS token: %v", err)
	}
	identity := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
		if httpRequest.Header.Get("Authorization") != "Bearer oidc-token" {
			t.Errorf("unexpected userinfo authorization: %q", httpRequest.Header.Get("Authorization"))
		}
		writer.Header().Set("Content-Type", "application/json")
		assert.Write(t, writer, `{"sub":"web-login-subject","email":"web@example.com","name":"Web User"}`)
	}))
	defer identity.Close()
	handler := &APIHandler{users: userapp.New(userRepo), tokens: identityapp.NewTokenAdministration(tokenRepo, credentials.NewSecret, credentials.Hash), identity: identityapp.New(oidc.NewOIDCProvider(identity.URL, nil), userRepo, tokenRepo, credentials.NewSecret, credentials.Hash), clientID: "web-client", oidcIssuer: "https://identity.example"}
	request := httptest.NewRequest(http.MethodPost, "/api/auth/exchange?client=web", nil)
	request.Header.Set("Authorization", "Bearer oidc-token")
	response := httptest.NewRecorder()
	handler.ExchangeToken(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	stillThere, err := tokenRepo.FindByTokenHash(context.Background(), credentials.Hash("ios-token"))
	if err != nil || stillThere.ID != existing.ID {
		t.Fatalf("web login revoked iOS token: %#v, %v", stillThere, err)
	}
	webTokens, err := tokenRepo.FindByUserIDAndName(context.Background(), user.ID, "Web App")
	if err != nil || len(webTokens) != 1 {
		t.Fatalf("expected one web token, got %d, %v", len(webTokens), err)
	}
}
