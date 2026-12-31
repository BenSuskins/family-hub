package httpapi

import (
	"net/http"
	"strings"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/go-chi/chi/v5"
)

type WidgetDeviceHandler struct {
	service *notifications.WidgetRefreshService
}

func NewWidgetDeviceHandler(service *notifications.WidgetRefreshService) *WidgetDeviceHandler {
	return &WidgetDeviceHandler{service: service}
}

func (w *WidgetDeviceHandler) Register(writer http.ResponseWriter, request *http.Request) {
	device, ok := decodePushDevice(writer, request)
	if !ok {
		return
	}
	bearer := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
	if err := w.service.Register(request.Context(), device, bearer); err != nil {
		writeAPIError(writer, request, 500, "failed to register widget device", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (w *WidgetDeviceHandler) Remove(writer http.ResponseWriter, request *http.Request) {
	if err := w.service.Remove(
		request.Context(),
		chi.URLParam(request, "id"),
		middleware.User(request.Context()).ID,
	); err != nil {
		writeAPIError(writer, request, 500, "failed to remove widget device", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
