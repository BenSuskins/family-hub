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

func New(store Store, location func(context.Context) (*time.Location, error), newID func() string, now func() time.Time) *Service {
	return &Service{store: store, location: location, newID: newID, now: now}
}

func (service *Service) Book(ctx context.Context) (domain.Book, error) {
	return service.store.Book(ctx)
}

func (service *Service) Create(ctx context.Context, job domain.Job) (domain.Job, error) {
	job.ID = service.newID()
	return save(ctx, job, service.store.InsertJob)
}

func (service *Service) Update(ctx context.Context, job domain.Job) (domain.Job, error) {
	return save(ctx, job, service.store.UpdateJob)
}

func save(ctx context.Context, job domain.Job, write func(context.Context, domain.Job) error) (domain.Job, error) {
	job, err := job.Normalize()
	if err != nil {
		return domain.Job{}, err
	}
	return job, write(ctx, job)
}

func (service *Service) Delete(ctx context.Context, id string) error {
	return service.store.DeleteJob(ctx, id)
}

func (service *Service) Complete(ctx context.Context, entry domain.Entry) error {
	location, err := service.location(ctx)
	if err != nil {
		return err
	}
	if err := entry.Validate(service.now().In(location).Format("2006-01-02")); err != nil {
		return err
	}
	return service.store.Complete(ctx, entry)
}

func (service *Service) Undo(ctx context.Context, entryID string) error {
	return service.store.Undo(ctx, entryID)
}

func (service *Service) SaveReminders(ctx context.Context, reminders domain.Reminders) error {
	if err := reminders.Validate(); err != nil {
		return err
	}
	return service.store.SaveReminders(ctx, reminders)
}
