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
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestAdminToolsRoutesRequireAdminAndServeMobileBackupAPI(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	tokens := sqlite.NewAPITokenRepository(database)
	createToken := func(subject string, role userapp.Role, value string) {
		t.Helper()
		user, err := users.Create(context.Background(), userapp.User{
			OIDCSubject: subject,
			Email:       subject + "@example.com",
			Name:        subject,
			Role:        role,
		})
		assert.NoError(t, err)
		assert.Must(tokens.Create(context.Background(), identityapp.TokenRecord{
			Name: "test", TokenHash: credentials.Hash(value), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID,
		}))(t)
	}
	createToken("admin", userapp.RoleAdmin, "admin-token")
	createToken("member", userapp.RoleMember, "member-token")
	application := New(database, config.Config{}, nil)

	request := func(method, path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(""))
		req.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		application.router.ServeHTTP(response, req)
		return response
	}

	for _, token := range []string{"member-token", "admin-token"} {
		if response := request(http.MethodGet, "/api/settings", token); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"meal_week_start":"friday"`) {
			t.Fatalf("settings read: %d %s", response.Code, response.Body.String())
		}
	}
	for _, check := range []struct {
		token  string
		status int
	}{{"member-token", http.StatusForbidden}, {"admin-token", http.StatusNoContent}, {"", http.StatusUnauthorized}} {
		req := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(`{"meal_week_start":"monday"}`))
		if check.token != "" {
			req.Header.Set("Authorization", "Bearer "+check.token)
		}
		response := httptest.NewRecorder()
		application.router.ServeHTTP(response, req)
		if response.Code != check.status {
			t.Fatalf("settings write: got %d, want %d", response.Code, check.status)
		}
	}
	if response := request(http.MethodGet, "/api/settings", "member-token"); !strings.Contains(response.Body.String(), `"meal_week_start":"monday"`) {
		t.Fatalf("shared settings: %s", response.Body.String())
	}

	checkAdminOnlyTools(t, request)
}

func checkAdminOnlyTools(t *testing.T, request func(method string, path string, token string) *httptest.ResponseRecorder) {
	if response := request(http.MethodGet, "/api/calendars", "member-token"); response.Code != http.StatusForbidden {
		t.Fatalf("member listed calendars: %d", response.Code)
	}
	if response := request(http.MethodGet, "/api/calendars", "admin-token"); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "[]") {
		t.Fatalf("admin calendar list response: %d %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodGet, "/api/admin/backup", "member-token"); response.Code != http.StatusForbidden {
		t.Fatalf("member downloaded database backup: %d", response.Code)
	}
	if response := request(http.MethodGet, "/api/admin/backup", "admin-token"); response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/gzip" {
		t.Fatalf("admin backup response: %d %s", response.Code, response.Header().Get("Content-Type"))
	}
	if response := request(http.MethodPost, "/api/admin/restore", "member-token"); response.Code != http.StatusForbidden {
		t.Fatalf("member restored database: %d", response.Code)
	}
	if response := request(http.MethodPost, "/api/admin/restore", "admin-token"); response.Code != http.StatusBadRequest {
		t.Fatalf("admin invalid restore response: %d", response.Code)
	}
}
