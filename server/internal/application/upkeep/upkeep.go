// Package upkeep manages services, checks and renewals around the home.
package upkeep

import (
	"context"
	"time"

	domain "github.com/bensuskins/family-hub/internal/domain/upkeep"
)

// Store keeps the household's upkeep. Its methods return the domain errors when an item does not exist.
type Store interface {
	Book(ctx context.Context) (domain.Book, error)
	InsertJob(ctx context.Context, job domain.Job) error
	UpdateJob(ctx context.Context, job domain.Job) error
	DeleteJob(ctx context.Context, id string) error
	// Complete records the entry and moves its job on, in one transaction. Repeating an entry changes nothing.
	Complete(ctx context.Context, entry domain.Entry) error
	// Undo removes an entry. When it was the job's latest, the job also returns to its earlier due date.
	Undo(ctx context.Context, entryID string) error
	SaveReminders(ctx context.Context, reminders domain.Reminders) error
}

type Service struct {
	store    Store
	location func(context.Context) (*time.Location, error)
	newID    func() string
	now      func() time.Time
}

func New(
	store Store,
	location func(context.Context) (*time.Location, error),
	newID func() string,
	now func() time.Time,
) *Service {
	return &Service{store: store, location: location, newID: newID, now: now}
}

func (s *Service) Book(ctx context.Context) (domain.Book, error) {
	return s.store.Book(ctx)
}

func (s *Service) Create(ctx context.Context, job domain.Job) (domain.Job, error) {
	job.ID = s.newID()
	return save(ctx, job, s.store.InsertJob)
}

func (s *Service) Update(ctx context.Context, job domain.Job) (domain.Job, error) {
	return save(ctx, job, s.store.UpdateJob)
}

func save(ctx context.Context, job domain.Job, write func(context.Context, domain.Job) error) (domain.Job, error) {
	job, err := job.Normalize()
	if err != nil {
		return domain.Job{}, err
	}
	return job, write(ctx, job)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	return s.store.DeleteJob(ctx, id)
}

func (s *Service) Complete(ctx context.Context, entry domain.Entry) error {
	location, err := s.location(ctx)
	if err != nil {
		return err
	}
	if err := entry.Validate(s.now().In(location).Format("2006-01-02")); err != nil {
		return err
	}
	return s.store.Complete(ctx, entry)
}

func (s *Service) Undo(ctx context.Context, entryID string) error {
	return s.store.Undo(ctx, entryID)
}

func (s *Service) SaveReminders(ctx context.Context, reminders domain.Reminders) error {
	if err := reminders.Validate(); err != nil {
		return err
	}
	return s.store.SaveReminders(ctx, reminders)
}
