package handlers

import (
	"errors"
	"net/http"

	billapp "github.com/bensuskins/family-hub/internal/application/bills"
	billdomain "github.com/bensuskins/family-hub/internal/domain/bills"
	"github.com/go-chi/chi/v5"
)

type BillHandler struct{ service *billapp.Service }

func NewBillHandler(service *billapp.Service) *BillHandler {
	return &BillHandler{service: service}
}

type billBody struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	AmountPence int     `json:"amountPence"`
	Period      string  `json:"period"`
	Due         int     `json:"due"`
	UserID      *string `json:"userID"`
}

func (body billBody) bill(id string) billdomain.Bill {
	bill := billdomain.Bill{ID: id, Name: body.Name, Category: body.Category, AmountPence: body.AmountPence, Period: billdomain.Period(body.Period), Due: body.Due}
	if body.UserID != nil {
		bill.UserID = *body.UserID
	}
	return bill
}

type billResponse struct {
	ID string `json:"id"`
	billBody
}

func billResponseFor(bill billdomain.Bill) billResponse {
	response := billResponse{ID: bill.ID, billBody: billBody{Name: bill.Name, Category: bill.Category, AmountPence: bill.AmountPence, Period: string(bill.Period), Due: bill.Due}}
	if bill.UserID != "" {
		response.UserID = &bill.UserID
	}
	return response
}

type billPersonResponse struct {
	UserID   string `json:"userID"`
	PayPence int    `json:"payPence"`
	Period   string `json:"period"`
	Share    int    `json:"share"`
}

type billBookResponse struct {
	Bills  []billResponse       `json:"bills"`
	People []billPersonResponse `json:"people"`
	Split  string               `json:"split"`
}

func (handler *BillHandler) List(writer http.ResponseWriter, request *http.Request) {
	book, err := handler.service.Book(request.Context())
	if err != nil {
		billFailure(writer, request, err)
		return
	}
	response := billBookResponse{Bills: make([]billResponse, len(book.Bills)), People: make([]billPersonResponse, len(book.People)), Split: string(book.Split)}
	for index, bill := range book.Bills {
		response.Bills[index] = billResponseFor(bill)
	}
	for index, person := range book.People {
		response.People[index] = billPersonResponse{UserID: person.UserID, PayPence: person.PayPence, Period: string(person.Period), Share: person.Share}
	}
	// Pay is private, so no copy may stay on a phone.
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, http.StatusOK, response)
}

func (handler *BillHandler) Create(writer http.ResponseWriter, request *http.Request) {
	var body billBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	bill, err := handler.service.Create(request.Context(), body.bill(""))
	if err != nil {
		billFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, billResponseFor(bill))
}

func (handler *BillHandler) Update(writer http.ResponseWriter, request *http.Request) {
	var body billBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	bill, err := handler.service.Update(request.Context(), body.bill(chi.URLParam(request, "id")))
	if err != nil {
		billFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, billResponseFor(bill))
}

func (handler *BillHandler) Delete(writer http.ResponseWriter, request *http.Request) {
	finishBillChange(writer, request, handler.service.Delete(request.Context(), chi.URLParam(request, "id")))
}

func (handler *BillHandler) SavePay(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		PayPence int    `json:"payPence"`
		Period   string `json:"period"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishBillChange(writer, request, handler.service.SavePay(request.Context(), billdomain.Person{UserID: chi.URLParam(request, "userID"), PayPence: body.PayPence, Period: billdomain.Period(body.Period)}))
}

func (handler *BillHandler) RemovePerson(writer http.ResponseWriter, request *http.Request) {
	finishBillChange(writer, request, handler.service.RemovePerson(request.Context(), chi.URLParam(request, "userID")))
}

func (handler *BillHandler) SaveSplit(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Split  string         `json:"split"`
		Shares map[string]int `json:"shares"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	finishBillChange(writer, request, handler.service.SaveSplit(request.Context(), billdomain.Split(body.Split), body.Shares))
}

func finishBillChange(writer http.ResponseWriter, request *http.Request, err error) {
	if err != nil {
		billFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func billFailure(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, billdomain.ErrNotFound), errors.Is(err, billdomain.ErrPerson):
		writeJSONError(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, billdomain.ErrInvalid):
		writeJSONError(writer, http.StatusBadRequest, err.Error())
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "bill change failed", err)
	}
}
