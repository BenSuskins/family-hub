package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type fakeWidgetSender struct{ sent []string }

func (f *fakeWidgetSender) RefreshWidgets(_ context.Context, device notifications.Device) error {
	f.sent = append(f.sent, device.ID)
	return nil
}

type widgetFixture struct {
	server  *Server
	sender  *fakeWidgetSender
	refresh func(context.Context) error
	now     time.Time
}

func newWidgetFixture(t *testing.T) *widgetFixture {
	t.Helper()
	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	tokens := sqlite.NewAPITokenRepository(database)
	for _, role := range []userapp.Role{userapp.RoleAdmin, userapp.RoleMember} {
		user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: string(role), Email: string(role) + "@example.com", Name: string(role), Role: role})
		assert.NoError(t, err)
		assert.Must(tokens.Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash(string(role)), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID}))(t)
	}
	fixture := &widgetFixture{sender: &fakeWidgetSender{}, now: time.Now()}
	server, workers := Compose(ctx, database, config.Config{}, Dependencies{WidgetSender: fixture.sender, Now: func() time.Time { return fixture.now }})
	fixture.server = server
	index := slices.IndexFunc(workers, func(worker Worker) bool { return worker.Name == "refreshing widgets" })
	fixture.refresh = workers[index].Run
	return fixture
}

func (w *widgetFixture) call(t *testing.T, method, path, token, body string, status int) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	w.server.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
}

// pushed returns the devices told to refresh since the last call.
func (w *widgetFixture) pushed(t *testing.T) []string {
	t.Helper()
	w.now = w.now.Add(20 * time.Minute)
	assert.NoError(t, w.refresh(context.Background()))
	sent := w.sender.sent
	w.sender.sent = nil
	return sent
}

func TestSavedChangesRefreshWidgets(t *testing.T) {
	fixture := newWidgetFixture(t)
	device := `{"token":"` + strings.Repeat("ab", 32) + `","environment":"sandbox"}`
	fixture.call(t, http.MethodPut, "/api/widget-devices/phone", "member", device, http.StatusNoContent)
	if sent := fixture.pushed(t); len(sent) != 0 {
		t.Fatalf("registering pushed to %v", sent)
	}
	fixture.call(t, http.MethodGet, "/api/shopping", "member", "", http.StatusOK)
	fixture.call(t, http.MethodPost, "/api/shopping/items", "member", `{"name":""}`, http.StatusBadRequest)
	if sent := fixture.pushed(t); len(sent) != 0 {
		t.Fatalf("nothing was saved, but pushed to %v", sent)
	}
	fixture.call(t, http.MethodPost, "/api/shopping/items", "member", `{"name":"Milk"}`, http.StatusCreated)
	if sent := fixture.pushed(t); !slices.Equal(sent, []string{"phone"}) {
		t.Fatalf("pushed to %v", sent)
	}
}

func TestWidgetDevicesFollowWhoeverIsSignedIn(t *testing.T) {
	fixture := newWidgetFixture(t)
	device := `{"token":"` + strings.Repeat("ab", 32) + `","environment":"sandbox"}`
	fixture.call(t, http.MethodPut, "/api/widget-devices/phone", "member", `{"token":"bad","environment":"sandbox"}`, http.StatusBadRequest)
	fixture.call(t, http.MethodPut, "/api/widget-devices/phone", "member", device, http.StatusNoContent)
	fixture.call(t, http.MethodPut, "/api/widget-devices/phone", "admin", device, http.StatusNoContent)
	fixture.call(t, http.MethodDelete, "/api/widget-devices/phone", "member", "", http.StatusNoContent)
	fixture.call(t, http.MethodPost, "/api/shopping/items", "member", `{"name":"Milk"}`, http.StatusCreated)
	if sent := fixture.pushed(t); !slices.Equal(sent, []string{"phone"}) {
		t.Fatalf("pushed to %v", sent)
	}
	fixture.call(t, http.MethodDelete, "/api/widget-devices/phone", "admin", "", http.StatusNoContent)
	fixture.call(t, http.MethodPost, "/api/shopping/items", "member", `{"name":"Eggs"}`, http.StatusCreated)
	if sent := fixture.pushed(t); len(sent) != 0 {
		t.Fatalf("a removed device was pushed to: %v", sent)
	}
}
