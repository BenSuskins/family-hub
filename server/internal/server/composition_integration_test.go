package server_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/server"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestCompositionSharesClockAcrossHTTPAndWorkers(t *testing.T) {
	ctx := context.Background()
	database := testutil.NewTestDatabase(t)
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "composition-clock", Email: "clock@example.com", Name: "Clock", Role: userapp.RoleMember})
	assert.NoError(t, err)
	_, err = sqlite.NewAPITokenRepository(database).Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("composition-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	assert.NoError(t, err)
	due := time.Date(2001, time.March, 15, 12, 0, 0, 0, time.UTC)
	chore, err := sqlite.NewChoreRepository(database).Create(ctx, choreapp.Chore{Name: "Future chore", CreatedByUserID: user.ID, DueDate: &due})
	assert.NoError(t, err)
	fixed := time.Date(2001, time.March, 5, 12, 0, 0, 0, time.UTC)
	application, workers := server.Compose(ctx, database, config.Config{}, server.Dependencies{Now: func() time.Time { return fixed }})
	t.Cleanup(func() { assert.NoError(t, application.Shutdown(context.Background())) })
	request := httptest.NewRequest(http.MethodGet, "/api/calendar", nil)
	request.Header.Set("Authorization", "Bearer composition-token")
	response := httptest.NewRecorder()
	application.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("calendar response = %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		Chores []struct{ ID string } `json:"chores"`
	}
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	if len(result.Chores) != 1 || result.Chores[0].ID != chore.ID {
		t.Fatalf("calendar does not use injected month: %s", response.Body.String())
	}
	checkWorkerSchedule(t, workers)
	assert.NoError(t, workerNamed(t, workers, "updating overdue chores").Run(ctx))
	saved, err := sqlite.NewChoreRepository(database).FindByID(ctx, chore.ID)
	assert.NoError(t, err)
	if saved.Status != choredomain.StatusPending {
		t.Fatalf("worker did not use injected clock: status %q", saved.Status)
	}
}

type cancelableCalendarTransport struct {
	started   chan struct{}
	stopped   chan struct{}
	calls     atomic.Int32
	startOnce sync.Once
	stopOnce  sync.Once
}

func (c *cancelableCalendarTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	c.startOnce.Do(func() { close(c.started) })
	<-request.Context().Done()
	c.stopOnce.Do(func() { close(c.stopped) })
	return nil, request.Context().Err()
}

func TestComposedShutdownCancelsWorkerAndCalendarRefresh(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "composition-shutdown", Email: "shutdown@example.com", Name: "Shutdown", Role: userapp.RoleMember})
	assert.NoError(t, err)
	_, err = sqlite.NewAPITokenRepository(database).Create(ctx, identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("shutdown-token"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	assert.NoError(t, err)
	subscriptions := sqlite.NewICalSubscriptionRepository(database)
	assert.NoError(t, subscriptions.Create(ctx, calendarapp.Subscription{ID: "calendar", Name: "Calendar", URL: "https://8.8.8.8/calendar.ics"}))
	now := time.Date(2001, time.March, 5, 12, 0, 0, 0, time.UTC)
	calendar := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"
	assert.NoError(t, subscriptions.UpdateCache(ctx, "calendar", calendar, now.Add(-time.Hour)))
	transport := &cancelableCalendarTransport{started: make(chan struct{}), stopped: make(chan struct{})}
	application, workers := server.Compose(root, database, config.Config{}, server.Dependencies{Now: func() time.Time { return now }, ICalClient: &http.Client{Transport: transport}})
	request := httptest.NewRequest(http.MethodGet, "/api/calendar", nil)
	request.Header.Set("Authorization", "Bearer shutdown-token")
	response := httptest.NewRecorder()
	application.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("calendar response = %d: %s", response.Code, response.Body.String())
	}
	waitFor(t, transport.started, "calendar refresh did not start")
	checkBlockedWorkerStops(t, database, workerNamed(t, workers, "sending chore reminders"), root, cancel)
	waitFor(t, transport.stopped, "calendar refresh did not stop after cancellation")
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	assert.NoError(t, application.Shutdown(shutdown))
	response = httptest.NewRecorder()
	application.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("calendar after shutdown = %d: %s", response.Code, response.Body.String())
	}
	if calls := transport.calls.Load(); calls != 1 {
		t.Fatalf("calendar refresh calls after shutdown = %d", calls)
	}
}

func checkWorkerSchedule(t *testing.T, workers []server.Worker) {
	t.Helper()
	wantWorkers := map[string]struct{ interval, timeout time.Duration }{
		"sending chore reminders":  {30 * time.Second, 25 * time.Second},
		"sending bin reminders":    {30 * time.Second, 25 * time.Second},
		"sending goal check-ins":   {30 * time.Second, 25 * time.Second},
		"sending goal assignments": {30 * time.Second, 25 * time.Second},
		"sending upkeep reminders": {30 * time.Second, 25 * time.Second},
		"refreshing widgets":       {30 * time.Second, 25 * time.Second},
		"updating goal periods":    {5 * time.Minute, 0},
		"updating overdue chores":  {5 * time.Minute, 0},
	}
	if len(workers) != len(wantWorkers) {
		t.Fatalf("worker count = %d, want %d", len(workers), len(wantWorkers))
	}
	for _, worker := range workers {
		want, found := wantWorkers[worker.Name]
		if !found || worker.Interval != want.interval || worker.Timeout != want.timeout {
			t.Fatalf("unexpected worker: %+v", worker)
		}
		delete(wantWorkers, worker.Name)
	}
}

func workerNamed(t *testing.T, workers []server.Worker, name string) server.Worker {
	t.Helper()
	index := slices.IndexFunc(workers, func(worker server.Worker) bool { return worker.Name == name })
	if index < 0 {
		t.Fatalf("worker missing: %s", name)
	}
	return workers[index]
}

func waitFor(t *testing.T, done <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal(failure)
	}
}

// checkBlockedWorkerStops holds the only database connection, so the worker is
// waiting for it when the context is cancelled.
func checkBlockedWorkerStops(t *testing.T, database *sql.DB, worker server.Worker, root context.Context, cancel context.CancelFunc) {
	t.Helper()
	transaction, err := database.BeginTx(context.Background(), nil)
	assert.NoError(t, err)
	defer assert.Succeeds(t, transaction.Rollback)
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() { close(started); done <- worker.Run(root) }()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("worker error = %v, want context canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}
