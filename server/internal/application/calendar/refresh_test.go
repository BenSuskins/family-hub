package calendar_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type refreshStore struct {
	mu      sync.Mutex
	sub     calendar.Subscription
	updated chan struct{}
}

func (r *refreshStore) FindAll(context.Context) ([]calendar.Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return []calendar.Subscription{r.sub}, nil
}

func (r *refreshStore) FindByID(context.Context, string) (calendar.Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sub, nil
}

func (r *refreshStore) UpdateCache(_ context.Context, _ string, data string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sub.CachedData = &data
	r.sub.LastFetchedAt = &at
	r.updated <- struct{}{}
	return nil
}

type refreshFeed struct {
	started chan struct{}
	release chan struct{}
	mu      sync.Mutex
	calls   int
	now     time.Time
}

func (r *refreshFeed) Fetch(ctx context.Context, _ string) (string, error) {
	r.mu.Lock()
	r.calls++
	if r.calls == 1 {
		close(r.started)
	}
	r.mu.Unlock()
	select {
	case <-r.release:
		return "new", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (r *refreshFeed) Parse(data, _, _ string, _, _ time.Time) ([]calendar.Event, error) {
	return []calendar.Event{{ID: data, StartTime: r.now}}, nil
}

func TestStaleFeedReturnsImmediatelyAndRefreshesOnce(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := "old"
	last := now.Add(-time.Hour)
	store := &refreshStore{sub: calendar.Subscription{ID: "a", CachedData: &old, LastFetchedAt: &last}, updated: make(chan struct{}, 4)}
	feed := &refreshFeed{started: make(chan struct{}), release: make(chan struct{}), now: now}
	service := calendar.New(context.Background(), store, feed, func() time.Time { return now })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan []calendar.Event, 1)
	go func() {
		events, err := service.Events(ctx, now, now.Add(time.Hour))
		assert.Check(t, err)
		result <- events
	}()
	select {
	case events := <-result:
		if len(events) != 1 || events[0].ID != "old" {
			t.Fatalf("events=%v", events)
		}
	case <-time.After(time.Second):
		close(feed.release)
		t.Fatal("stale request waited for refresh")
	}
	select {
	case <-feed.started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not start")
	}
	cancel()
	events, err := service.Events(context.Background(), now, now.Add(time.Hour))
	if err != nil || len(events) != 1 || events[0].ID != "old" {
		t.Fatalf("events=%v err=%v", events, err)
	}
	feed.mu.Lock()
	calls := feed.calls
	feed.mu.Unlock()
	if calls != 1 {
		t.Fatalf("fetches=%d", calls)
	}
	close(feed.release)
	select {
	case <-store.updated:
	case <-time.After(time.Second):
		t.Fatal("refresh did not complete after request cancellation")
	}
	events, err = service.Events(context.Background(), now, now.Add(time.Hour))
	if err != nil || len(events) != 1 || events[0].ID != "new" {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

func TestForceRefreshWaitsForBackgroundRefresh(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := "old"
	last := now.Add(-time.Hour)
	store := &refreshStore{sub: calendar.Subscription{ID: "a", CachedData: &old, LastFetchedAt: &last}, updated: make(chan struct{}, 4)}
	feed := &refreshFeed{started: make(chan struct{}), release: make(chan struct{}), now: now}
	service := calendar.New(context.Background(), store, feed, func() time.Time { return now })
	if _, err := service.Events(context.Background(), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	<-feed.started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := service.ForceRefreshByID(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("force refresh error=%v", err)
	}
	done := make(chan error, 1)
	go func() { done <- service.ForceRefreshByID(context.Background(), "a") }()
	close(feed.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("force refresh did not complete")
	}
	feed.mu.Lock()
	defer feed.mu.Unlock()
	if feed.calls != 2 {
		t.Fatalf("fetches=%d", feed.calls)
	}
}

func TestShutdownCancelsBackgroundRefreshAndStopsScheduling(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := "old"
	last := now.Add(-time.Hour)
	store := &refreshStore{sub: calendar.Subscription{ID: "a", CachedData: &old, LastFetchedAt: &last}, updated: make(chan struct{}, 2)}
	feed := &refreshFeed{started: make(chan struct{}), release: make(chan struct{}), now: now}
	root, cancel := context.WithCancel(context.Background())
	service := calendar.New(root, store, feed, func() time.Time { return now })
	if _, err := service.Events(context.Background(), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	<-feed.started
	cancel()
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Events(context.Background(), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	feed.mu.Lock()
	calls := feed.calls
	feed.mu.Unlock()
	if calls != 1 {
		t.Fatalf("refresh calls after shutdown=%d", calls)
	}
	select {
	case <-store.updated:
		t.Fatal("cancelled refresh updated cache")
	default:
	}
}
