package chores

import (
	"context"
	"errors"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

type History struct {
	Items      []Chore
	NextCursor string
}

func (s *Service) History(ctx context.Context, limit int, cursor, definitionID string) (History, error) {
	if limit < 1 || limit > 100 {
		return History{}, errors.New("limit must be between 1 and 100")
	}
	filter := Filter{IncludeHistory: true, HistoryOnly: true, OrderBy: OrderHistory, Limit: limit + 1, AfterID: cursor}
	if definitionID != "" {
		filter.SeriesID = &definitionID
	}
	items, err := s.choreRepo.FindAll(ctx, filter)
	if err != nil {
		return History{}, err
	}
	if items == nil {
		items = []Chore{}
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	return History{Items: items, NextCursor: next}, nil
}

func (s *Service) UpdateExistingChore(ctx context.Context, task Chore, eligible []string) (Chore, error) {
	if task.Status == choredomain.StatusSkipped || task.Status == choredomain.StatusSuperseded {
		return Chore{}, ErrAlreadyComplete
	}
	if task.SeriesID == nil {
		task.SeriesID = &task.ID
	}
	if eligible == nil {
		definition, err := s.Definition(ctx, *task.SeriesID)
		if err != nil {
			return Chore{}, err
		}
		eligible = definition.Chore.EligibleAssignees
	}
	if err := s.UpdateDefinition(ctx, task, eligible); err != nil {
		return Chore{}, err
	}
	return s.choreRepo.FindByID(ctx, task.ID)
}

func (s *Service) DeleteExistingChore(ctx context.Context, task Chore) error {
	if task.SeriesID != nil {
		return s.DeleteSeriesDefinition(ctx, *task.SeriesID)
	}
	return nil
}

func (s *Service) FindChore(ctx context.Context, id string) (Chore, error) {
	return s.choreRepo.FindByID(ctx, id)
}

func (s *Service) FindChores(ctx context.Context, filter Filter) ([]Chore, error) {
	return s.choreRepo.FindAll(ctx, filter)
}
