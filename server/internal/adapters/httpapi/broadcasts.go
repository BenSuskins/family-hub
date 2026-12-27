package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/google/uuid"
)

type broadcastResponse struct {
	Accepted int `json:"accepted"`
	Failed   int `json:"failed"`
}

type BroadcastHandler struct {
	service   *notifications.BroadcastService
	available bool
	now       func() time.Time
}

func NewBroadcastHandler(service *notifications.BroadcastService, available bool, now func() time.Time) *BroadcastHandler {
	return &BroadcastHandler{service: service, available: available, now: now}
}

func (handler *BroadcastHandler) Send(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		RequestID string `json:"requestID"`
		Message   string `json:"message"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	body.Message = strings.TrimSpace(body.Message)
	if _, err := uuid.Parse(body.RequestID); err != nil || body.Message == "" || utf8.RuneCountInString(body.Message) > 500 {
		writeJSONError(writer, 400, "a request UUID and a message of 1 to 500 characters are required")
		return
	}
	if !handler.available {
		writeJSONError(writer, 503, "push notifications are not configured on the server")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 25*time.Second)
	defer cancel()
	result, err := handler.service.Send(ctx, body.RequestID, middleware.GetUser(request.Context()).ID, body.Message, handler.now())
	if err != nil {
		if errors.Is(err, notifications.ErrBroadcastConflict) {
			writeJSONError(writer, 409, "request identifier already used for another broadcast")
			return
		}
		writeAPIError(writer, request, 500, "failed to send family broadcast", err)
		return
	}
	writeJSON(writer, 200, broadcastResponse(result))
}
