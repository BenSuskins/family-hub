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

func (handler *APIHandler) ListChores(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	filter := choreapp.ChoreFilter{}

	if status := request.URL.Query().Get("status"); status != "" {
		s := choredomain.Status(status)
		filter.Status = &s
	}
	if assignedTo := request.URL.Query().Get("assigned_to"); assignedTo != "" {
		filter.AssignedToUser = &assignedTo
	}

	chores, err := handler.choreService.FindChores(ctx, filter)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chores", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChores(chores))
}

func (handler *APIHandler) GetChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	chore, err := handler.choreService.FindChore(ctx, chi.URLParam(request, "id"))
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

func (handler *APIHandler) CompleteChore(writer http.ResponseWriter, request *http.Request) {
	handler.completeChore(writer, request, middleware.GetUser(request.Context()).ID)
}

func (handler *APIHandler) completeChore(writer http.ResponseWriter, request *http.Request, userID string) {
	err := handler.choreService.CompleteChore(request.Context(), chi.URLParam(request, "id"), userID)
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, choreapp.ErrChoreAlreadyComplete):
		writeJSONError(writer, http.StatusConflict, "chore is already complete")
	case errors.Is(err, choreapp.ErrChoreNotFound):
		writeJSONError(writer, http.StatusNotFound, "chore not found")
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to complete chore", err)
	}
}

// findChore loads the chore in the path, or writes the error and reports false.
func (handler *APIHandler) findChore(writer http.ResponseWriter, request *http.Request) (choreapp.Chore, bool) {
	chore, err := handler.choreService.FindChore(request.Context(), chi.URLParam(request, "id"))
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
func (b choreAPIBody) applyTo(chore *choreapp.Chore) {
	recurrenceType := choredomain.RecurrenceNone
	if b.RecurrenceType != "" {
		recurrenceType = choredomain.RecurrenceType(b.RecurrenceType)
	}
	chore.RecurrenceType = recurrenceType
	chore.RecurrenceValue = buildRecurrenceValueFrom(
		recurrenceType, b.RecurrenceInterval, b.RecurrenceDays, b.RecurrenceDayOfMonth, b.RecurrenceUnit,
	)
	chore.RecurOnComplete = b.RecurOnComplete

	chore.CategoryID = nonEmpty(b.CategoryID)
	chore.DueTime = nonEmpty(b.DueTime)
	chore.DueDate = editedDate(b.DueDate, chore.DueDate)
	chore.RecurrenceUntil = editedDate(b.RecurrenceUntil, chore.RecurrenceUntil)
	chore.RecurrenceCount = nil
	if b.RecurrenceCount != nil && *b.RecurrenceCount > 0 {
		chore.RecurrenceCount = b.RecurrenceCount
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

func (handler *APIHandler) CreateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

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

	created, err := handler.choreService.CreateChore(ctx, chore, body.Assignees)
	if err != nil {
		writeAPIError(writer, request, 500, "failed to create chore", err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapChore(created))
}

func (handler *APIHandler) UpdateChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	chore, found := handler.findChore(writer, request)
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
	updated, err := handler.choreService.UpdateExistingChore(ctx, chore, body.Assignees)
	if err != nil {
		if errors.Is(err, choreapp.ErrChoreAlreadyComplete) {
			writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
			return
		}
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChore(updated))
}

func (handler *APIHandler) DeleteChore(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	task, found := handler.findChore(writer, request)
	if !found {
		return
	}
	if err := handler.choreService.DeleteExistingChore(ctx, task); err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
