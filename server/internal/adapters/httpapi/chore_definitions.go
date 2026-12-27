package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	"github.com/go-chi/chi/v5"
)

func (a *APIHandler) ListChoreDefinitions(writer http.ResponseWriter, request *http.Request) {
	result, err := a.choreService.Definitions(request.Context(), request.URL.Query().Get("include_inactive") == "true")
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore definitions", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChoreDefinitions(result))
}

func (a *APIHandler) GetChoreDefinition(writer http.ResponseWriter, request *http.Request) {
	detail, err := a.choreService.Definition(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChoreDefinition(detail))
}

func choreDefinitionError(writer http.ResponseWriter, request *http.Request, err error) {
	if errors.Is(err, choreapp.ErrChoreNotFound) || errors.Is(err, choreapp.ErrDefinitionNotFound) {
		writeJSONError(writer, http.StatusNotFound, "chore definition not found")
	} else {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to change chore definition", err)
	}
}

func (a *APIHandler) CreateChoreDefinition(writer http.ResponseWriter, request *http.Request) {
	var body choreAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}
	task := choreapp.Chore{
		Name:            body.Name,
		Description:     body.Description,
		CreatedByUserID: middleware.User(request.Context()).ID,
	}
	body.applyTo(&task)
	created, err := a.choreService.Create(request.Context(), task, body.Assignees)
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	detail, err := a.choreService.Definition(request.Context(), *created.SeriesID)
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapChoreDefinition(detail))
}

func (a *APIHandler) UpdateChoreDefinition(writer http.ResponseWriter, request *http.Request) {
	detail, err := a.choreService.Definition(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	if detail.DeletedAt != nil {
		writeJSONError(writer, http.StatusConflict, "chore definition is deleted")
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
	task := detail.Chore
	task.Name = body.Name
	task.Description = body.Description
	body.applyTo(&task)
	eligible := body.Assignees
	if eligible == nil {
		eligible = detail.Chore.EligibleAssignees
	}
	if err := a.choreService.UpdateDefinition(request.Context(), task, eligible); err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	updated, err := a.choreService.Definition(request.Context(), detail.ID)
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChoreDefinition(updated))
}

func (a *APIHandler) DeleteChoreDefinition(writer http.ResponseWriter, request *http.Request) {
	detail, err := a.choreService.Definition(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	if err := a.choreService.DeleteSeriesDefinition(request.Context(), detail.ID); err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (a *APIHandler) SkipChore(writer http.ResponseWriter, request *http.Request) {
	err := a.choreService.Skip(request.Context(), chi.URLParam(request, "id"), middleware.User(request.Context()).ID)
	if errors.Is(err, choreapp.ErrAlreadyComplete) {
		writeJSONError(writer, http.StatusConflict, "chore is no longer outstanding")
		return
	}
	if err != nil {
		choreDefinitionError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (a *APIHandler) ChoreHistory(writer http.ResponseWriter, request *http.Request) {
	limit := 50
	if value := request.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			writeJSONError(writer, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		limit = parsed
	}
	history, err := a.choreService.History(
		request.Context(),
		limit,
		request.URL.Query().Get("cursor"),
		request.URL.Query().Get("definition_id"),
	)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load chore history", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapChoreHistory(history))
}
