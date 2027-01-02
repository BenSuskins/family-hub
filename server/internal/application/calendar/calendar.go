package calendar

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

type Store interface {
	FindByID(context.Context, string) (Subscription, error)
	FindAll(context.Context) ([]Subscription, error)
	UpdateCache(context.Context, string, string, time.Time) error
}
type Feed interface {
	Fetch(context.Context, string) (string, error)
	Parse(data, subscriptionID, color string, start, end time.Time) ([]Event, error)
}
type Service struct {
	subRepo      Store
	feed         Feed
	now          func() time.Time
	cacheTTL     time.Duration
	refreshMutex sync.Mutex
	refreshing   map[string]chan struct{}
	lifecycle    context.Context
	cancel       context.CancelFunc
	stopping     bool
	background   sync.WaitGroup
}

func New(ctx context.Context, store Store, feed Feed, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	lifecycle, cancel := context.WithCancel(ctx)
	return &Service{
		subRepo:    store,
		feed:       feed,
		now:        now,
		cacheTTL:   30 * time.Minute,
		refreshing: make(map[string]chan struct{}),
		lifecycle:  lifecycle,
		cancel:     cancel,
	}
}

func (s *Service) ForceRefreshByID(ctx context.Context, id string) error {
	sub, err := s.subRepo.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("finding subscription: %w", err)
	}
	for {
		done, started, allowed := s.beginRefresh(sub.ID, false)
		if !allowed {
			return context.Canceled
		}
		if started {
			defer s.endRefresh(sub.ID)
			return s.refresh(ctx, sub)
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *Service) Events(ctx context.Context, start, end time.Time) ([]Event, error) {
	subs, err := s.subRepo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading subscriptions: %w", err)
	}

	var events []Event
	for _, sub := range subs {
		subEvents, err := s.fetchSubscription(ctx, sub, start, end)
		if err != nil {
			slog.WarnContext(ctx, "skipping ical subscription", "subscription_id", sub.ID, "error", err)
			continue
		}
		for _, event := range subEvents {
			if event.overlaps(start, end) {
				events = append(events, event)
			}
		}
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].StartTime.Before(events[j].StartTime)
	})

	return events, nil
}

func (e Event) overlaps(start, end time.Time) bool {
	if e.EndTime != nil && e.EndTime.After(e.StartTime) {
		return e.StartTime.Before(end) && e.EndTime.After(start)
	}
	return !e.StartTime.Before(start) && e.StartTime.Before(end)
}

func (s *Service) fetchSubscription(ctx context.Context, sub Subscription, start, end time.Time) ([]Event, error) {
	needsFetch := sub.LastFetchedAt == nil || s.now().Sub(*sub.LastFetchedAt) > s.cacheTTL
	switch {
	case needsFetch && sub.CachedData != nil:
		s.refreshInBackground(sub)
	case needsFetch:
		sub.CachedData = s.fetchNow(ctx, sub)
	}

	if sub.CachedData == nil {
		return nil, fmt.Errorf("no cached data for subscription %s", sub.ID)
	}

	return s.feed.Parse(*sub.CachedData, sub.ID, sub.Color, start, end)
}

func (s *Service) refreshInBackground(sub Subscription) {
	if _, started, _ := s.beginRefresh(sub.ID, true); !started {
		return
	}
	go func() {
		defer s.background.Done()
		defer s.endRefresh(sub.ID)
		refreshContext, cancel := context.WithTimeout(s.lifecycle, 30*time.Second)
		defer cancel()
		if err := s.refresh(refreshContext, sub); err != nil && s.lifecycle.Err() == nil {
			slog.WarnContext(refreshContext, "refreshing ical subscription", "subscription_id", sub.ID, "error", err)
		}
	}()
}

// fetchNow returns nil when the feed cannot be read.
func (s *Service) fetchNow(ctx context.Context, sub Subscription) *string {
	data, err := s.feed.Fetch(ctx, sub.URL)
	if err != nil {
		slog.WarnContext(ctx, "fetching ical subscription", "subscription_id", sub.ID, "error", err)
		return nil
	}
	if err := s.subRepo.UpdateCache(ctx, sub.ID, data, s.now()); err != nil {
		slog.ErrorContext(ctx, "updating ical cache", "error", err)
	}
	return &data
}

func (s *Service) refresh(ctx context.Context, sub Subscription) error {
	data, err := s.feed.Fetch(ctx, sub.URL)
	if err != nil {
		return fmt.Errorf("fetching url: %w", err)
	}
	return s.subRepo.UpdateCache(ctx, sub.ID, data, s.now())
}

func (s *Service) beginRefresh(identifier string, background bool) (<-chan struct{}, bool, bool) {
	s.refreshMutex.Lock()
	defer s.refreshMutex.Unlock()
	if s.stopping || s.lifecycle.Err() != nil {
		return nil, false, false
	}
	if done, ok := s.refreshing[identifier]; ok {
		return done, false, true
	}
	done := make(chan struct{})
	s.refreshing[identifier] = done
	if background {
		s.background.Add(1)
	}
	return done, true, true
}

func (s *Service) endRefresh(id string) {
	s.refreshMutex.Lock()
	defer s.refreshMutex.Unlock()
	close(s.refreshing[id])
	delete(s.refreshing, id)
}

func (s *Service) Shutdown(ctx context.Context) error {
	s.refreshMutex.Lock()
	s.stopping = true
	s.cancel()
	s.refreshMutex.Unlock()
	done := make(chan struct{})
	go func() { s.background.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
