package httpapi

import (
	"errors"
	"net/http"

	shoppingdomain "github.com/bensuskins/family-hub/internal/domain/shopping"
	"github.com/go-chi/chi/v5"
)

func (h *HouseholdHandler) RegisterShopping(router chi.Router) {
	router.Get("/api/shopping", h.ListShopping)
	router.Post("/api/shopping/items", h.CreateShopping)
	router.Patch("/api/shopping/items/{id}", h.UpdateShopping)
	router.Delete("/api/shopping/items/{id}", h.DeleteShopping)
	router.Delete("/api/shopping/purchased", h.ClearShopping)
	router.Post("/api/shopping/items/{id}/restock", h.RestockShopping)
}

func (h *HouseholdHandler) ListShopping(writer http.ResponseWriter, request *http.Request) {
	items, err := h.shopping.List(request.Context())
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, shoppingResponses(items))
}

func (h *HouseholdHandler) CreateShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Name            string  `json:"name"`
		InventoryItemID *string `json:"inventoryItemID"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := h.shopping.Create(request.Context(), body.Name, body.InventoryItemID)
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, shoppingResponseFor(item))
}

func (h *HouseholdHandler) UpdateShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Name      *string `json:"name"`
		Purchased *bool   `json:"purchased"`
		Version   int     `json:"version"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := h.shopping.Update(
		request.Context(),
		chi.URLParam(request, "id"),
		shoppingdomain.Change{Name: body.Name, Purchased: body.Purchased, Version: body.Version},
	)
	if err != nil {
		shoppingFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, shoppingResponseFor(item))
}

func (h *HouseholdHandler) DeleteShopping(writer http.ResponseWriter, request *http.Request) {
	finishChange(writer, request, h.shopping.Delete(request.Context(), chi.URLParam(request, "id")), shoppingFailure)
}

func (h *HouseholdHandler) ClearShopping(writer http.ResponseWriter, request *http.Request) {
	finishChange(writer, request, h.shopping.ClearPurchased(request.Context()), shoppingFailure)
}

func (h *HouseholdHandler) RestockShopping(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		PurchaseID string `json:"purchaseID"`
		Quantity   *int   `json:"quantity"`
		Level      *int   `json:"level"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := h.shopping.Restock(
		request.Context(),
		chi.URLParam(request, "id"),
		shoppingdomain.Restock{PurchaseID: body.PurchaseID, Quantity: body.Quantity, Level: body.Level},
	)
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
	return shoppingResponse{
		ID:              item.ID,
		Name:            item.Name,
		InventoryItemID: item.InventoryItemID,
		Purchased:       item.Purchased,
		PurchaseID:      item.PurchaseID,
		Restocked:       item.Restocked,
		Version:         item.Version,
	}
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
