package calendar_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/calendar"
)

type storeFake struct{ subscriptions []calendar.Subscription }

func (s *storeFake) FindAll(context.Context) ([]calendar.Subscription, error) {
	return s.subscriptions, nil
}

func (s *storeFake) FindByID(context.Context, string) (calendar.Subscription, error) {
	return s.subscriptions[0], nil
}
func (s *storeFake) UpdateCache(context.Context, string, string, time.Time) error { return nil }

type feedFake struct {
	fetched int
	events  []calendar.Event
}

func (f *feedFake) Fetch(context.Context, string) (string, error) {
	f.fetched++
	return "", errors.New("offline")
}

func (f *feedFake) Parse(string, string, string, time.Time, time.Time) ([]calendar.Event, error) {
	return f.events, nil
}

func TestStaleCacheRemainsAvailableWhenFeedFails(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cached := "old feed"
	last := now.Add(-time.Hour)
	store := &storeFake{subscriptions: []calendar.Subscription{{ID: "a", CachedData: &cached, LastFetchedAt: &last}}}
	feed := &feedFake{events: []calendar.Event{{ID: "in", StartTime: now}, {ID: "out", StartTime: now.Add(3 * time.Hour)}}}
	service := calendar.New(context.Background(), store, feed, func() time.Time { return now })
	events, err := service.Events(context.Background(), now, now.Add(time.Hour))
	if err != nil || len(events) != 1 || events[0].ID != "in" {
		t.Fatalf("events=%+v error=%v", events, err)
	}
}

func TestFreshCacheDoesNotFetchFeed(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cached := "cached feed"
	last := now.Add(-29 * time.Minute)
	store := &storeFake{subscriptions: []calendar.Subscription{{ID: "a", CachedData: &cached, LastFetchedAt: &last}}}
	feed := &feedFake{events: []calendar.Event{{ID: "event", StartTime: now}}}
	service := calendar.New(context.Background(), store, feed, func() time.Time { return now })
	events, err := service.Events(context.Background(), now, now.Add(time.Hour))
	if err != nil || feed.fetched != 0 || len(events) != 1 {
		t.Fatalf("events=%+v fetches=%d error=%v", events, feed.fetched, err)
	}
}
