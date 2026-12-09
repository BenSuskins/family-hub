package handlers

import (
	"time"

	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
)

type choreResponse struct {
	IsForecast      bool
	ID              string
	Name            string
	Description     string
	CreatedByUserID string
	CategoryID      *string

	AssignedToUserID  *string
	LastAssignedIndex int
	EligibleAssignees []string

	DueDate *time.Time
	DueTime *string

	RecurrenceType  string
	RecurrenceValue string
	RecurOnComplete bool
	SeriesID        *string

	RecurrenceUntil *time.Time
	RecurrenceCount *int

	Status            string
	ResolvedAt        *time.Time
	ResolvedByUserID  *string
	CompletedAt       *time.Time
	CompletedByUserID *string

	CreatedAt time.Time
	UpdatedAt time.Time
}

func mapChore(task choreapp.Chore) choreResponse {
	return choreResponse{
		IsForecast:        task.IsForecast,
		ID:                task.ID,
		Name:              task.Name,
		Description:       task.Description,
		CreatedByUserID:   task.CreatedByUserID,
		CategoryID:        task.CategoryID,
		AssignedToUserID:  task.AssignedToUserID,
		LastAssignedIndex: task.LastAssignedIndex,
		EligibleAssignees: task.EligibleAssignees,
		DueDate:           task.DueDate,
		DueTime:           task.DueTime,
		RecurrenceType:    string(task.RecurrenceType),
		RecurrenceValue:   task.RecurrenceValue,
		RecurOnComplete:   task.RecurOnComplete,
		SeriesID:          task.SeriesID,
		RecurrenceUntil:   task.RecurrenceUntil,
		RecurrenceCount:   task.RecurrenceCount,
		Status:            string(task.Status),
		ResolvedAt:        task.ResolvedAt,
		ResolvedByUserID:  task.ResolvedByUserID,
		CompletedAt:       task.CompletedAt,
		CompletedByUserID: task.CompletedByUserID,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
	}
}

func mapChores(items []choreapp.Chore) []choreResponse {
	result := make([]choreResponse, len(items))
	for i, task := range items {
		result[i] = mapChore(task)
	}
	return result
}

type choreDefinitionResponse struct {
	ID          string
	Chore       choreResponse
	CurrentTask *choreResponse
	Active      bool
	DeletedAt   *time.Time
}

func mapChoreDefinition(value choreapp.ChoreDefinition) choreDefinitionResponse {
	result := choreDefinitionResponse{
		ID: value.ID, Chore: mapChore(value.Chore), Active: value.Active, DeletedAt: value.DeletedAt,
	}
	if value.CurrentTask != nil {
		task := mapChore(*value.CurrentTask)
		result.CurrentTask = &task
	}
	return result
}

func mapChoreDefinitions(items []choreapp.ChoreDefinition) []choreDefinitionResponse {
	result := make([]choreDefinitionResponse, len(items))
	for i, item := range items {
		result[i] = mapChoreDefinition(item)
	}
	return result
}

type choreHistoryResponse struct {
	Items      []choreResponse
	NextCursor string
}

func mapChoreHistory(value choreapp.ChoreHistory) choreHistoryResponse {
	return choreHistoryResponse{Items: mapChores(value.Items), NextCursor: value.NextCursor}
}
