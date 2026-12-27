package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/go-chi/chi/v5"
)

func (a *APIHandler) ListChores(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	filter := choreapp.Filter{}

	if status := request.URL.Query().Get("status"); status != "" {
		s := choredomain.Status(status)
		filter.Status = &s
	}
	if assignedTo := request.URL.Query().Get("assigned_to"); assignedTo != "" {
		filter.AssignedToUser = &assignedTo
	}

	chores, err := a.choreService.FindChores(ctx, filter)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chores", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChores(chores))
}

func (a *APIHandler) GetChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	chore, err := a.choreService.FindChore(ctx, chi.URLParam(request, "id"))
	if err != nil {
		writeJSONError(writer, http.StatusNotFound, "chore not found")
		return
	}
	if chore.Status == choredomain.StatusSkipped || chore.Status == choredomain.StatusSuperseded {
		writeJSONError(writer, 409, "chore is no longer outstanding")
		return
	}
	writeJSON(writer, http.StatusOK, mapChore(chore))
}

func (a *APIHandler) CompleteChore(writer http.ResponseWriter, request *http.Request) {
	a.completeChore(writer, request, middleware.User(request.Context()).ID)
}

func (a *APIHandler) completeChore(writer http.ResponseWriter, request *http.Request, userID string) {
	err := a.choreService.Complete(request.Context(), chi.URLParam(request, "id"), userID)
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, choreapp.ErrAlreadyComplete):
		writeJSONError(writer, http.StatusConflict, "chore is already complete")
	case errors.Is(err, choreapp.ErrChoreNotFound):
		writeJSONError(writer, http.StatusNotFound, "chore not found")
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to complete chore", err)
	}
}

// findChore loads the chore in the path, or writes the error and reports false.
func (a *APIHandler) findChore(writer http.ResponseWriter, request *http.Request) (choreapp.Chore, bool) {
	chore, err := a.choreService.FindChore(request.Context(), chi.URLParam(request, "id"))
	if errors.Is(err, choreapp.ErrChoreNotFound) {
		writeJSONError(writer, http.StatusNotFound, "chore not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore", err)
	}
	return chore, err == nil
}

type choreAPIBody struct {
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	CategoryID           *string  `json:"categoryId,omitempty"`
	Assignees            []string `json:"assignees,omitempty"`
	DueDate              *string  `json:"dueDate,omitempty"`
	DueTime              *string  `json:"dueTime,omitempty"`
	RecurrenceType       string   `json:"recurrenceType,omitempty"`
	RecurrenceInterval   int      `json:"recurrenceInterval,omitempty"`
	RecurrenceDays       []string `json:"recurrenceDays,omitempty"`
	RecurrenceDayOfMonth int      `json:"recurrenceDayOfMonth,omitempty"`
	RecurrenceUnit       string   `json:"recurrenceUnit,omitempty"`
	RecurrenceUntil      *string  `json:"recurrenceUntil,omitempty"`
	RecurrenceCount      *int     `json:"recurrenceCount,omitempty"`
	RecurOnComplete      bool     `json:"recurOnComplete,omitempty"`
}

// Absent optional fields clear their target so an edit can remove a value.
func (c choreAPIBody) applyTo(chore *choreapp.Chore) {
	recurrenceType := choredomain.RecurrenceNone
	if c.RecurrenceType != "" {
		recurrenceType = choredomain.RecurrenceType(c.RecurrenceType)
	}
	chore.RecurrenceType = recurrenceType
	chore.RecurrenceValue = buildRecurrenceValueFrom(
		recurrenceType, c.RecurrenceInterval, c.RecurrenceDays, c.RecurrenceDayOfMonth, c.RecurrenceUnit,
	)
	chore.RecurOnComplete = c.RecurOnComplete

	chore.CategoryID = nonEmpty(c.CategoryID)
	chore.DueTime = nonEmpty(c.DueTime)
	chore.DueDate = editedDate(c.DueDate, chore.DueDate)
	chore.RecurrenceUntil = editedDate(c.RecurrenceUntil, chore.RecurrenceUntil)
	chore.RecurrenceCount = nil
	if c.RecurrenceCount != nil && *c.RecurrenceCount > 0 {
		chore.RecurrenceCount = c.RecurrenceCount
	}
}

func nonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

// editedDate keeps the current date when the new one cannot be read.
func editedDate(value *string, current *time.Time) *time.Time {
	if nonEmpty(value) == nil {
		return nil
	}
	date, err := time.Parse(DateFormat, *value)
	if err != nil {
		return current
	}
	return &date
}

func (a *APIHandler) CreateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	var body choreAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	chore := choreapp.Chore{
		Name:            body.Name,
		Description:     body.Description,
		CreatedByUserID: user.ID,
	}
	body.applyTo(&chore)

	created, err := a.choreService.Create(ctx, chore, body.Assignees)
	if err != nil {
		writeAPIError(writer, request, 500, "failed to create chore", err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapChore(created))
}

func (a *APIHandler) UpdateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	chore, found := a.findChore(writer, request)
	if !found {
		return
	}

	if chore.Status == choredomain.StatusSkipped || chore.Status == choredomain.StatusSuperseded {
		writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
		return
	}
	var body choreAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	chore.Name = body.Name
	chore.Description = body.Description
	body.applyTo(&chore)
	updated, err := a.choreService.UpdateExistingChore(ctx, chore, body.Assignees)
	if err != nil {
		if errors.Is(err, choreapp.ErrAlreadyComplete) {
			writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
			return
		}
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChore(updated))
}

func (a *APIHandler) DeleteChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	task, found := a.findChore(writer, request)
	if !found {
		return
	}
	if err := a.choreService.DeleteExistingChore(ctx, task); err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
