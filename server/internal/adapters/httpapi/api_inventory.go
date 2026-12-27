package httpapi

import (
	"errors"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
	"github.com/go-chi/chi/v5"
)

type areaAPIBody struct {
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
	Tint string `json:"tint,omitempty"`
}

type itemAPIBody struct {
	Name         string `json:"name"`
	TrackingMode string `json:"trackingMode,omitempty"`
	Quantity     int    `json:"quantity"`
	Level        int    `json:"level"`
	Unit         string `json:"unit,omitempty"`
	LowAt        int    `json:"lowAt"`
}

// ListInventory returns every area with its items nested — a single call backs
// the iOS Inventory home screen (areas list + running-low rollup).
func (handler *APIHandler) ListInventory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	areas, err := handler.inventoryService.FindAllAreas(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load inventory", err)
		return
	}
	writeJSON(writer, http.StatusOK, inventoryAreaResponses(areas))
}

func (handler *APIHandler) CreateInventoryArea(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body areaAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := handler.inventoryService.CreateArea(ctx, inventorydomain.Area{
		Name:            body.Name,
		Icon:            body.Icon,
		Tint:            body.Tint,
		CreatedByUserID: user.ID,
	})
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create area", err)
		return
	}
	writeJSON(writer, http.StatusCreated, inventoryAreaResponseFor(created))
}

func (handler *APIHandler) UpdateInventoryArea(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	area, found := handler.findArea(writer, request)
	if !found {
		return
	}

	var body areaAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	area.Name = body.Name
	if body.Icon != "" {
		area.Icon = body.Icon
	}
	if body.Tint != "" {
		area.Tint = body.Tint
	}

	updated, err := handler.inventoryService.SaveArea(ctx, area)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update area", err)
		return
	}
	writeJSON(writer, http.StatusOK, inventoryAreaResponseFor(updated))
}

func (handler *APIHandler) DeleteInventoryArea(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	area, found := handler.findArea(writer, request)
	if !found {
		return
	}

	if err := handler.inventoryService.DeleteArea(ctx, area.ID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete area", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) CreateInventoryItem(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)
	area, found := handler.findArea(writer, request)
	if !found {
		return
	}

	var body itemAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := handler.inventoryService.CreateItem(ctx, inventorydomain.Item{
		AreaID:          area.ID,
		Name:            body.Name,
		TrackingMode:    body.TrackingMode,
		Quantity:        body.Quantity,
		Level:           body.Level,
		Unit:            body.Unit,
		LowAt:           body.LowAt,
		CreatedByUserID: user.ID,
	})
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create item", err)
		return
	}
	writeJSON(writer, http.StatusCreated, inventoryItemResponseFor(created))
}

func (handler *APIHandler) UpdateInventoryItem(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	item, found := handler.findItem(writer, request)
	if !found {
		return
	}

	var body itemAPIBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	item.Name = body.Name
	item.TrackingMode = body.TrackingMode
	item.Quantity = body.Quantity
	item.Level = body.Level
	item.Unit = body.Unit
	item.LowAt = body.LowAt

	updated, err := handler.inventoryService.SaveItem(ctx, item)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update item", err)
		return
	}
	writeJSON(writer, http.StatusOK, inventoryItemResponseFor(updated))
}

func (handler *APIHandler) DeleteInventoryItem(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	item, found := handler.findItem(writer, request)
	if !found {
		return
	}

	if err := handler.inventoryService.DeleteItem(ctx, item.ID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete item", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler *APIHandler) UpdateInventoryStock(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Quantity      *int64 `json:"quantity"`
		QuantityDelta *int64 `json:"quantityDelta"`
		Level         *int64 `json:"level"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	item, err := handler.stockService.Update(request.Context(), chi.URLParam(request, "id"), inventorydomain.StockChange{Quantity: body.Quantity, QuantityDelta: body.QuantityDelta, Level: body.Level})
	if err != nil {
		switch {
		case errors.Is(err, inventorydomain.ErrItemNotFound):
			writeJSONError(writer, http.StatusNotFound, "item not found")
		case errors.Is(err, inventorydomain.ErrInvalidStockChange):
			writeJSONError(writer, http.StatusBadRequest, "supply one valid stock value for the item's tracking mode")
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to update stock", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, inventoryItemResponseFor(item))
}

// findArea loads the area in the path, or writes the error and reports false.
func (handler *APIHandler) findArea(writer http.ResponseWriter, request *http.Request) (inventorydomain.Area, bool) {
	area, err := handler.inventoryService.FindAreaByID(request.Context(), chi.URLParam(request, "id"))
	if errors.Is(err, inventorydomain.ErrAreaNotFound) {
		writeJSONError(writer, http.StatusNotFound, "area not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load area", err)
	}
	return area, err == nil
}

// findItem loads the item in the path, or writes the error and reports false.
func (handler *APIHandler) findItem(writer http.ResponseWriter, request *http.Request) (inventorydomain.Item, bool) {
	item, err := handler.inventoryService.FindItemByID(request.Context(), chi.URLParam(request, "id"))
	if errors.Is(err, inventorydomain.ErrItemNotFound) {
		writeJSONError(writer, http.StatusNotFound, "item not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load item", err)
	}
	return item, err == nil
}
