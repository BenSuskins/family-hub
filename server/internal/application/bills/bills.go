// Package bills manages household bills, pay and how the bills are split.
package bills

import (
	"context"

	domain "github.com/bensuskins/family-hub/internal/domain/bills"
)

// Store keeps the household's bills. Its methods return the domain errors when a bill or person does not exist.
type Store interface {
	Book(ctx context.Context) (domain.Book, error)
	InsertBill(ctx context.Context, bill domain.Bill) error
	UpdateBill(ctx context.Context, bill domain.Bill) error
	DeleteBill(ctx context.Context, id string) error
	SavePerson(ctx context.Context, person domain.Person) error
	// RemovePerson also shares any bills that were only theirs, and returns to an equal split.
	RemovePerson(ctx context.Context, userID string) error
	SaveSplit(ctx context.Context, split domain.Split, shares map[string]int) error
}

type Service struct {
	store Store
	newID func() string
}

func New(store Store, newID func() string) *Service {
	return &Service{store: store, newID: newID}
}

func (service *Service) Book(ctx context.Context) (domain.Book, error) {
	return service.store.Book(ctx)
}

func (service *Service) Create(ctx context.Context, bill domain.Bill) (domain.Bill, error) {
	bill.ID = service.newID()
	return service.save(ctx, bill, service.store.InsertBill)
}

func (service *Service) Update(ctx context.Context, bill domain.Bill) (domain.Bill, error) {
	return service.save(ctx, bill, service.store.UpdateBill)
}

func (service *Service) save(ctx context.Context, bill domain.Bill, write func(context.Context, domain.Bill) error) (domain.Bill, error) {
	bill, err := bill.Normalize()
	if err != nil {
		return domain.Bill{}, err
	}
	if bill.UserID != "" {
		book, err := service.store.Book(ctx)
		if err != nil {
			return domain.Bill{}, err
		}
		if !book.HasPerson(bill.UserID) {
			return domain.Bill{}, domain.ErrPerson
		}
	}
	return bill, write(ctx, bill)
}

func (service *Service) Delete(ctx context.Context, id string) error {
	return service.store.DeleteBill(ctx, id)
}

func (service *Service) SavePay(ctx context.Context, person domain.Person) error {
	if err := person.Validate(); err != nil {
		return err
	}
	return service.store.SavePerson(ctx, person)
}

func (service *Service) RemovePerson(ctx context.Context, userID string) error {
	return service.store.RemovePerson(ctx, userID)
}

func (service *Service) SaveSplit(ctx context.Context, split domain.Split, shares map[string]int) error {
	book, err := service.store.Book(ctx)
	if err != nil {
		return err
	}
	if err := book.CheckSplit(split, shares); err != nil {
		return err
	}
	return service.store.SaveSplit(ctx, split, shares)
}
