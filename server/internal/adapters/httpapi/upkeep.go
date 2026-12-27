package httpapi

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

func (u upkeepJobBody) job(id string) upkeepdomain.Job {
	return upkeepdomain.Job{
		ID:           id,
		Name:         u.Name,
		Due:          u.DueDate,
		RepeatMonths: u.RepeatMonths,
		CostPence:    u.CostPence,
		Contact:      u.Contact,
	}
}

type upkeepJobResponse struct {
	ID string `json:"id"`
	upkeepJobBody
}

func upkeepJobResponseFor(job upkeepdomain.Job) upkeepJobResponse {
	return upkeepJobResponse{
		ID: job.ID,
		upkeepJobBody: upkeepJobBody{
			Name:         job.Name,
			DueDate:      job.Due,
			RepeatMonths: job.RepeatMonths,
			CostPence:    job.CostPence,
			Contact:      job.Contact,
		},
	}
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

func (u *UpkeepHandler) List(writer http.ResponseWriter, request *http.Request) {
	book, err := u.service.Book(request.Context())
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	response := upkeepBookResponse{
		Jobs:    make([]upkeepJobResponse, len(book.Jobs)),
		History: make([]upkeepEntryResponse, len(book.History)),
		Reminders: upkeepRemindersResponse{
			Enabled:       book.Reminders.Enabled,
			LeadDays:      book.Reminders.LeadDays,
			PushAvailable: u.pushAvailable,
		},
	}
	for index, job := range book.Jobs {
		response.Jobs[index] = upkeepJobResponseFor(job)
	}
	for index, entry := range book.History {
		response.History[index] = upkeepEntryResponse{
			ID:        entry.ID,
			Name:      entry.Name,
			DoneOn:    entry.DoneOn,
			CostPence: entry.CostPence,
		}
		if entry.JobID != "" {
			response.History[index].JobID = &entry.JobID
		}
	}
	writeJSON(writer, http.StatusOK, response)
}

func (u *UpkeepHandler) Create(writer http.ResponseWriter, request *http.Request) {
	var body upkeepJobBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	job, err := u.service.Create(request.Context(), body.job(""))
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, upkeepJobResponseFor(job))
}

func (u *UpkeepHandler) Update(writer http.ResponseWriter, request *http.Request) {
	var body upkeepJobBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	job, err := u.service.Update(request.Context(), body.job(chi.URLParam(request, "id")))
	if err != nil {
		upkeepFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, upkeepJobResponseFor(job))
}

func (u *UpkeepHandler) Delete(writer http.ResponseWriter, request *http.Request) {
	finishChange(writer, request, u.service.Delete(request.Context(), chi.URLParam(request, "id")), upkeepFailure)
}

func (u *UpkeepHandler) Complete(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		ID        string `json:"id"`
		DoneOn    string `json:"doneOn"`
		CostPence int    `json:"costPence"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishChange(
		writer,
		request,
		u.service.Complete(
			request.Context(),
			upkeepdomain.Entry{
				ID:        body.ID,
				JobID:     chi.URLParam(request, "id"),
				DoneOn:    body.DoneOn,
				CostPence: body.CostPence,
			},
		),
		upkeepFailure,
	)
}

func (u *UpkeepHandler) Undo(writer http.ResponseWriter, request *http.Request) {
	finishChange(writer, request, u.service.Undo(request.Context(), chi.URLParam(request, "id")), upkeepFailure)
}

func (u *UpkeepHandler) SaveReminders(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Enabled  bool `json:"enabled"`
		LeadDays int  `json:"leadDays"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishChange(
		writer,
		request,
		u.service.SaveReminders(
			request.Context(),
			upkeepdomain.Reminders{Enabled: body.Enabled, LeadDays: body.LeadDays},
		),
		upkeepFailure,
	)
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
