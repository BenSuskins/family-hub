package handlers

import (
	"errors"
	"net/http"

	upkeepapp "github.com/bensuskins/family-hub/internal/application/upkeep"
	upkeepdomain "github.com/bensuskins/family-hub/internal/domain/upkeep"
	"github.com/go-chi/chi/v5"
)

type UpkeepHandler struct {
	service       *upkeepapp.Service
	pushAvailable bool
}

func NewUpkeepHandler(service *upkeepapp.Service, pushAvailable bool) *UpkeepHandler {
	return &UpkeepHandler{service: service, pushAvailable: pushAvailable}
}

type upkeepJobBody struct {
	Name         string `json:"name"`
	DueDate      string `json:"dueDate"`
	RepeatMonths int    `json:"repeatMonths"`
	CostPence    int    `json:"costPence"`
	Contact      string `json:"contact"`
}

func (body upkeepJobBody) job(id string) upkeepdomain.Job {
	return upkeepdomain.Job{ID: id, Name: body.Name, Due: body.DueDate, RepeatMonths: body.RepeatMonths, CostPence: body.CostPence, Contact: body.Contact}
}

type upkeepJobResponse struct {
	ID string `json:"id"`
	upkeepJobBody
}

func upkeepJobResponseFor(job upkeepdomain.Job) upkeepJobResponse {
	return upkeepJobResponse{ID: job.ID, upkeepJobBody: upkeepJobBody{Name: job.Name, DueDate: job.Due, RepeatMonths: job.RepeatMonths, CostPence: job.CostPence, Contact: job.Contact}}
}

type upkeepEntryResponse struct {
	ID        string  `json:"id"`
	JobID     *string `json:"jobID"`
	Name      string  `json:"name"`
	DoneOn    string  `json:"doneOn"`
	CostPence int     `json:"costPence"`
}

type upkeepRemindersResponse struct {
	Enabled       bool `json:"enabled"`
	LeadDays      int  `json:"leadDays"`
	PushAvailable bool `json:"pushAvailable"`
}

type upkeepBookResponse struct {
	Jobs      []upkeepJobResponse     `json:"jobs"`
	History   []upkeepEntryResponse   `json:"history"`
	Reminders upkeepRemindersResponse `json:"reminders"`
}

func (handler *UpkeepHandler) List(writer http.ResponseWriter, request *http.Request) {
	book, err := handler.service.Book(request.Context())
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	response := upkeepBookResponse{
		Jobs: make([]upkeepJobResponse, len(book.Jobs)), History: make([]upkeepEntryResponse, len(book.History)),
		Reminders: upkeepRemindersResponse{Enabled: book.Reminders.Enabled, LeadDays: book.Reminders.LeadDays, PushAvailable: handler.pushAvailable},
	}
	for index, job := range book.Jobs {
		response.Jobs[index] = upkeepJobResponseFor(job)
	}
	for index, entry := range book.History {
		response.History[index] = upkeepEntryResponse{ID: entry.ID, Name: entry.Name, DoneOn: entry.DoneOn, CostPence: entry.CostPence}
		if entry.JobID != "" {
			response.History[index].JobID = &entry.JobID
		}
	}
	writeJSON(writer, http.StatusOK, response)
}

func (handler *UpkeepHandler) Create(writer http.ResponseWriter, request *http.Request) {
	var body upkeepJobBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	job, err := handler.service.Create(request.Context(), body.job(""))
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, upkeepJobResponseFor(job))
}

func (handler *UpkeepHandler) Update(writer http.ResponseWriter, request *http.Request) {
	var body upkeepJobBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	job, err := handler.service.Update(request.Context(), body.job(chi.URLParam(request, "id")))
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, upkeepJobResponseFor(job))
}

func (handler *UpkeepHandler) Delete(writer http.ResponseWriter, request *http.Request) {
	finishUpkeepChange(writer, request, handler.service.Delete(request.Context(), chi.URLParam(request, "id")))
}

func (handler *UpkeepHandler) Complete(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		ID        string `json:"id"`
		DoneOn    string `json:"doneOn"`
		CostPence int    `json:"costPence"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishUpkeepChange(writer, request, handler.service.Complete(request.Context(), upkeepdomain.Entry{ID: body.ID, JobID: chi.URLParam(request, "id"), DoneOn: body.DoneOn, CostPence: body.CostPence}))
}

func (handler *UpkeepHandler) Undo(writer http.ResponseWriter, request *http.Request) {
	finishUpkeepChange(writer, request, handler.service.Undo(request.Context(), chi.URLParam(request, "id")))
}

func (handler *UpkeepHandler) SaveReminders(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Enabled  bool `json:"enabled"`
		LeadDays int  `json:"leadDays"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishUpkeepChange(writer, request, handler.service.SaveReminders(request.Context(), upkeepdomain.Reminders{Enabled: body.Enabled, LeadDays: body.LeadDays}))
}

func finishUpkeepChange(writer http.ResponseWriter, request *http.Request, err error) {
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func upkeepFailure(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, upkeepdomain.ErrNotFound):
		writeJSONError(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, upkeepdomain.ErrInvalid):
		writeJSONError(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, upkeepdomain.ErrConflict):
		writeJSONError(writer, http.StatusConflict, err.Error())
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "upkeep change failed", err)
	}
}
