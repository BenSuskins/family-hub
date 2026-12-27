package chores

import (
	"context"
	"errors"
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

var ErrDefinitionNotFound = errors.New("chore definition not found")

type Definition struct {
	ID          string
	Chore       Chore
	CurrentTask *Chore
	Active      bool
	DeletedAt   *time.Time
}

func (s *Service) Definitions(ctx context.Context, includeInactive bool) ([]Definition, error) {
	definitions, err := s.seriesRepo.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	result := []Definition{}
	for _, definition := range definitions {
		detail, err := s.Definition(ctx, definition.ID)
		if err != nil {
			return nil, err
		}
		if includeInactive || detail.Active {
			result = append(result, detail)
		}
	}
	return result, nil
}

func (s *Service) Definition(ctx context.Context, identifier string) (Definition, error) {
	definition, err := s.seriesRepo.FindByID(ctx, identifier)
	if err != nil {
		return Definition{}, err
	}
	if definition == nil {
		return Definition{}, ErrDefinitionNotFound
	}
	task := Chore{
		ID:                identifier,
		Name:              definition.Name,
		Description:       definition.Description,
		CreatedByUserID:   definition.CreatedByUserID,
		SeriesID:          &identifier,
		EligibleAssignees: definition.EligibleAssignees,
		Status:            choredomain.StatusPending,
	}
	task = applySeriesRule(task, definition)
	result := Definition{ID: identifier, Chore: task, DeletedAt: definition.DeletedAt}
	if definition.DeletedAt != nil {
		return result, nil
	}
	tasks, err := s.choreRepo.FindAll(
		ctx,
		Filter{
			SeriesID: &identifier,
			Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue},
		},
	)
	if err != nil {
		return result, err
	}
	if len(tasks) > 0 {
		result.CurrentTask = &tasks[0]
		result.Active = true
		result.Chore.DueDate = tasks[0].DueDate
		result.Chore.AssignedToUserID = tasks[0].AssignedToUserID
	}
	return result, nil
}
