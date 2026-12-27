package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestDisplayPairingRoutesEnforceScopeAndRevocation(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	users := sqlite.NewUserRepository(database)
	tokens := sqlite.NewAPITokenRepository(database)
	admin, err := users.Create(ctx, userapp.User{OIDCSubject: "pair-route-admin", Email: "pair-route@example.com", Name: "Admin", Role: userapp.RoleAdmin})
	assert.NoError(t, err)
	assert.Must(tokens.Create(ctx, identityapp.TokenRecord{Name: "Web App", TokenHash: credentials.Hash("admin-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: admin.ID}))(t)
	member, err := users.Create(ctx, userapp.User{OIDCSubject: "pair-route-member", Email: "pair-member@example.com", Name: "Member", Role: userapp.RoleMember})
	assert.NoError(t, err)
	assert.Must(tokens.Create(ctx, identityapp.TokenRecord{Name: "Web App", TokenHash: credentials.Hash("member-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: member.ID}))(t)
	application := New(database, config.Config{}, nil)
	for _, test := range []struct {
		method string
		path   string
		token  string
		want   int
	}{{http.MethodGet, "/api/display/home-info", "admin-token", http.StatusUnauthorized}, {http.MethodGet, "/api/displays", "member-token", http.StatusForbidden}, {http.MethodPost, "/api/display-pairing/challenges/challenge/approve", "", http.StatusUnauthorized}} {
		request := httptest.NewRequest(test.method, test.path, strings.NewReader(`{"name":"Kitchen","pairingCode":"`+strings.Repeat("a", 64)+`"}`))
		if test.token != "" {
			request.Header.Set("Authorization", "Bearer "+test.token)
		}
		response := httptest.NewRecorder()
		application.router.ServeHTTP(response, request)
		if response.Code != test.want {
			t.Errorf("%s %s with token %t returned %d, want %d", test.method, test.path, test.token != "", response.Code, test.want)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/api/display-pairing/challenges", nil)
	response := httptest.NewRecorder()
	application.router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create challenge: %d %s", response.Code, response.Body.String())
	}
	var challenge struct {
		ID   string `json:"challengeId"`
		Code string `json:"pairingCode"`
	}
	assert.NoError(t, json.NewDecoder(response.Body).Decode(&challenge))
	request = httptest.NewRequest(http.MethodPost, "/api/display-pairing/challenges/"+challenge.ID+"/approve", strings.NewReader(`{"name":"Kitchen","pairingCode":"`+challenge.Code+`"}`))
	request.Header.Set("Authorization", "Bearer admin-token")
	response = httptest.NewRecorder()
	application.router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("approve challenge: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/api/display-pairing/challenges/"+challenge.ID+"/claim", strings.NewReader(`{"pairingCode":"`+challenge.Code+`"}`))
	response = httptest.NewRecorder()
	application.router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("claim challenge: %d %s", response.Code, response.Body.String())
	}
	var claimed struct {
		Token string `json:"token"`
	}
	assert.NoError(t, json.NewDecoder(response.Body).Decode(&claimed))
	checkClaimedDisplay(t, application, challenge.ID, claimed.Token)
}

func checkClaimedDisplay(t *testing.T, application *Server, displayID, displayToken string) {
	t.Helper()
	response := send(application, http.MethodGet, "/api/display/settings", displayToken, "")
	if sections := enabledSections(t, response); response.Code != http.StatusOK || !slices.Contains(sections, "inventory") {
		t.Fatalf("new display settings = %d %v, expected inventory enabled", response.Code, sections)
	}
	for _, sections := range []string{`["calendar","inventory"]`, `["calendar"]`} {
		response := send(application, http.MethodPatch, "/api/displays/"+displayID, "admin-token", `{"enabledSections":`+sections+`}`)
		if response.Code != http.StatusOK {
			t.Fatalf("save sections %s: %d %s", sections, response.Code, response.Body.String())
		}
	}
	response = send(application, http.MethodGet, "/api/display/settings", displayToken, "")
	if sections := enabledSections(t, response); !slices.Equal(sections, []string{"calendar"}) {
		t.Fatalf("saved sections changed unexpectedly: %v", sections)
	}
	for _, step := range []struct {
		method, path, token string
		want                int
	}{
		{http.MethodGet, "/api/display/home-info", displayToken, http.StatusOK},
		{http.MethodGet, "/api/me", displayToken, http.StatusUnauthorized},
		{http.MethodDelete, "/api/displays/" + displayID, "admin-token", http.StatusNoContent},
		{http.MethodGet, "/api/display/home-info", displayToken, http.StatusUnauthorized},
	} {
		if response := send(application, step.method, step.path, step.token, ""); response.Code != step.want {
			t.Fatalf("%s %s returned %d, want %d: %s", step.method, step.path, response.Code, step.want, response.Body.String())
		}
	}
}

func send(application *Server, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	application.router.ServeHTTP(response, request)
	return response
}

func enabledSections(t *testing.T, response *httptest.ResponseRecorder) []string {
	t.Helper()
	var settings struct {
		EnabledSections []string `json:"enabledSections"`
	}
	assert.NoError(t, json.NewDecoder(response.Body).Decode(&settings))
	return settings.EnabledSections
}

func TestScratchpadRoutesPersistSharedStrokesAndRejectInvalidColors(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(context.Background(), userapp.User{OIDCSubject: "scratchpad-route", Email: "scratchpad-route@example.com", Name: "Member", Role: userapp.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	tokens := sqlite.NewAPITokenRepository(database)
	if _, err := tokens.Create(context.Background(), identityapp.TokenRecord{Name: "Web App", TokenHash: credentials.Hash("scratch-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID}); err != nil {
		t.Fatal(err)
	}
	application := New(database, config.Config{}, nil)
	save := httptest.NewRequest(http.MethodPut, "/api/scratchpad", strings.NewReader(`{"strokes":[{"color":"#3c654c","points":[{"x":0.2,"y":0.7}]}]}`))
	save.Header.Set("Authorization", "Bearer scratch-token")
	saved := httptest.NewRecorder()
	application.router.ServeHTTP(saved, save)
	if saved.Code != http.StatusOK {
		t.Fatalf("save scratchpad: %d %s", saved.Code, saved.Body.String())
	}
	read := httptest.NewRequest(http.MethodGet, "/api/scratchpad", nil)
	read.Header.Set("Authorization", "Bearer scratch-token")
	loaded := httptest.NewRecorder()
	application.router.ServeHTTP(loaded, read)
	if loaded.Code != http.StatusOK || !strings.Contains(loaded.Body.String(), `"x":0.2`) {
		t.Fatalf("read scratchpad: %d %s", loaded.Code, loaded.Body.String())
	}
	invalid := httptest.NewRequest(http.MethodPut, "/api/scratchpad", strings.NewReader(`{"strokes":[{"color":"#ffffff","points":[{"x":0.2,"y":0.7}]}]}`))
	invalid.Header.Set("Authorization", "Bearer scratch-token")
	rejected := httptest.NewRecorder()
	application.router.ServeHTTP(rejected, invalid)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("invalid color returned %d", rejected.Code)
	}
}
