package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	"github.com/google/uuid"
)

type fakeBroadcastSender struct {
	messages []notifications.PushMessage
	expires  []time.Time
	attempts map[string]int
}

func (sender *fakeBroadcastSender) SendMessage(ctx context.Context, device notifications.Device, message notifications.PushMessage, id string, expires time.Time) error {
	sender.messages = append(sender.messages, message)
	sender.expires = append(sender.expires, expires)
	sender.attempts[device.ID]++
	if device.ID == "member" && sender.attempts[device.ID] == 1 {
		return &notifications.PushError{Reason: "unavailable", Retry: true}
	}
	return nil
}

func TestAdminBroadcastIsValidatedAndDoesNotRepeatOnRetry(t *testing.T) {
	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	users := sqlite.NewUserRepository(database)
	tokens := sqlite.NewAPITokenRepository(database)
	for _, role := range []userapp.Role{userapp.RoleAdmin, userapp.RoleMember} {
		user, err := users.Create(ctx, userapp.User{OIDCSubject: string(role), Email: string(role) + "@example.com", Name: string(role), Role: role})
		assert.NoError(t, err)
		assert.Must(tokens.Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash(string(role)), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID}))(t)
		assert.NoError(t, sqlite.NewNotificationRepository(database).Register(ctx, notifications.Device{ID: string(role), UserID: user.ID, Token: string(role), Environment: "sandbox"}))
	}
	sender := &fakeBroadcastSender{attempts: map[string]int{}}
	started := time.Date(2026, time.April, 8, 17, 0, 0, 0, time.UTC)
	now := started
	server, _ := Compose(ctx, database, config.Config{}, Dependencies{MessageSender: sender, Now: func() time.Time { return now }})
	call := func(body, token string, status int) notifications.BroadcastResult {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/notifications/broadcast", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("got %d want %d: %s", response.Code, status, response.Body.String())
		}
		var result notifications.BroadcastResult
		if status == 200 {
			assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		}
		return result
	}
	identifier := uuid.NewString()
	body := `{"requestID":"` + identifier + `","message":"Dinner is ready."}`
	call(body, "member", 403)
	call(`{"requestID":"`+identifier+`","message":"  "}`, "admin", 400)
	for attempt := range 2 {
		result := call(body, "admin", 200)
		if result.Accepted != attempt+1 || result.Failed != 1-attempt {
			t.Fatalf("result: %+v", result)
		}
		now = now.Add(time.Minute)
	}
	if len(sender.messages) != 3 || sender.attempts["admin"] != 1 || sender.attempts["member"] != 2 || sender.messages[0].Body != "Dinner is ready." {
		t.Fatalf("messages: %v", sender.messages)
	}
	for _, expires := range sender.expires {
		if !expires.Equal(started.Add(5 * time.Minute)) {
			t.Fatalf("retry changed expiry: got %s, want %s", expires, started.Add(5*time.Minute))
		}
	}
	call(`{"requestID":"`+identifier+`","message":"Different message"}`, "admin", 409)
}
