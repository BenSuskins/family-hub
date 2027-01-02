package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/adapters/telemetry"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/server"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type refusingTransport struct{}

func (refusingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return nil, errors.New("refused " + request.URL.String())
}

// The calendar's address holds the key that opens it, and its name is often a person's.
func TestLogsDoNotIdentifyTheHousehold(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(telemetry.NewLogHandler(&logs, slog.LevelDebug)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "leak-subject", Email: "leak@example.com", Name: "leak-name", Role: userapp.RoleMember})
	assert.NoError(t, err)
	_, err = sqlite.NewAPITokenRepository(database).Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("leak-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	assert.NoError(t, err)
	assert.NoError(t, sqlite.NewICalSubscriptionRepository(database).Create(ctx, calendarapp.Subscription{Name: "leak-calendar", URL: "https://calendar.example.com/leak-key/basic.ics", Color: "blue"}))
	application, _ := server.Compose(ctx, database, config.Config{}, server.Dependencies{ICalClient: &http.Client{Transport: refusingTransport{}}})
	t.Cleanup(func() { assert.NoError(t, application.Shutdown(context.Background())) })

	for _, path := range []string{"/api/calendar?search=leak", "/cook/leak-code", "/leak-path", "/metrics"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer leak-token")
		request.RemoteAddr = "81.2.69.160:1234"
		application.ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, personal := range []string{"leak", user.ID, "81.2.69.160"} {
		if strings.Contains(logs.String(), personal) {
			t.Errorf("%q is in the log:\n%s", personal, logs.String())
		}
	}
	for _, expected := range []string{"fetching ical subscription", `"route":"/cook/{code}"`} {
		if !strings.Contains(logs.String(), expected) {
			t.Errorf("missing %s in:\n%s", expected, logs.String())
		}
	}
}

// Run it with: go test -run '^$' -bench . -benchmem ./internal/server
func BenchmarkDashboard(b *testing.B) {
	previous := slog.Default()
	slog.SetDefault(slog.New(telemetry.NewLogHandler(io.Discard, slog.LevelInfo)))
	b.Cleanup(func() { slog.SetDefault(previous) })
	ctx := context.Background()
	database := testutil.NewTestDatabase(b)
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "subject", Email: "member@example.com", Name: "Member", Role: userapp.RoleMember})
	assert.NoError(b, err)
	_, err = sqlite.NewAPITokenRepository(database).Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	assert.NoError(b, err)
	application, _ := server.Compose(ctx, database, config.Config{}, server.Dependencies{})
	b.Cleanup(func() { assert.NoError(b, application.Shutdown(context.Background())) })
	for client := 0; b.Loop(); client++ {
		request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
		request.Header.Set("Authorization", "Bearer token")
		// Each request comes from another address, so that the rate limit does not stop it.
		request.RemoteAddr = fmt.Sprintf("10.%d.%d.%d:1234", client>>16&255, client>>8&255, client&255)
		response := httptest.NewRecorder()
		application.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			b.Fatalf("status = %d: %s", response.Code, response.Body)
		}
	}
}
