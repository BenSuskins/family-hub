package handlers

import (
	"errors"
	"net/http"

	shoppingdomain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/go-chi/chi/v5"
)

func (handler *HouseholdHandler) RegisterShopping(router chi.Router) {
	router.Get("/api/shopping", handler.ListShopping)
	router.Post("/api/shopping/items", handler.CreateShopping)
	router.Patch("/api/shopping/items/{id}", handler.UpdateShopping)
	router.Delete("/api/shopping/items/{id}", handler.DeleteShopping)
	router.Delete("/api/shopping/purchased", handler.ClearShopping)
	router.Post("/api/shopping/items/{id}/restock", handler.RestockShopping)
}

func (handler *HouseholdHandler) ListShopping(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.shopping.List(request.Context())
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, shoppingResponses(items))
}

func (handler *HouseholdHandler) CreateShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Name            string  `json:"name"`
		InventoryItemID *string `json:"inventoryItemID"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := handler.shopping.Create(request.Context(), body.Name, body.InventoryItemID)
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, shoppingResponseFor(item))
}

func (handler *HouseholdHandler) UpdateShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Name      *string `json:"name"`
		Purchased *bool   `json:"purchased"`
		Version   int     `json:"version"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := handler.shopping.Update(request.Context(), chi.URLParam(request, "id"), shoppingdomain.Change{Name: body.Name, Purchased: body.Purchased, Version: body.Version})
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, shoppingResponseFor(item))
}

func (handler *HouseholdHandler) DeleteShopping(writer http.ResponseWriter, request *http.Request) {
	if err := handler.shopping.Delete(request.Context(), chi.URLParam(request, "id")); err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *HouseholdHandler) ClearShopping(writer http.ResponseWriter, request *http.Request) {
	if err := handler.shopping.ClearPurchased(request.Context()); err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *HouseholdHandler) RestockShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		PurchaseID string `json:"purchaseID"`
		Quantity   *int   `json:"quantity"`
		Level      *int   `json:"level"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := handler.shopping.Restock(request.Context(), chi.URLParam(request, "id"), shoppingdomain.Restock{PurchaseID: body.PurchaseID, Quantity: body.Quantity, Level: body.Level})
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, shoppingResponseFor(item))
}

func shoppingFailure(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, shoppingdomain.ErrNotFound):
		writeJSONError(writer, http.StatusNotFound, "item not found")
	case errors.Is(err, shoppingdomain.ErrConflict):
		writeJSONError(writer, http.StatusConflict, err.Error())
	case errors.Is(err, shoppingdomain.ErrInvalid):
		writeJSONError(writer, http.StatusBadRequest, err.Error())
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "shopping change failed", err)
	}
}

type shoppingResponse struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	InventoryItemID *string `json:"inventoryItemID"`
	Purchased       bool    `json:"purchased"`
	PurchaseID      *string `json:"purchaseID"`
	Restocked       bool    `json:"restocked"`
	Version         int     `json:"version"`
}

func shoppingResponseFor(item shoppingdomain.Item) shoppingResponse {
	return shoppingResponse{ID: item.ID, Name: item.Name, InventoryItemID: item.InventoryItemID, Purchased: item.Purchased, PurchaseID: item.PurchaseID, Restocked: item.Restocked, Version: item.Version}
}

func shoppingResponses(items []shoppingdomain.Item) []shoppingResponse {
	if items == nil {
		return nil
	}
	result := make([]shoppingResponse, len(items))
	for index, item := range items {
		result[index] = shoppingResponseFor(item)
	}
	return result
}
