package httpapi

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/go-chi/chi/v5"
)

type choreRemindersResponse struct {
	Enabled       bool      `json:"enabled"`
	Times         [2]string `json:"times"`
	Timezone      string    `json:"timezone"`
	PushAvailable bool      `json:"pushAvailable"`
}

type ChoreReminderHandler struct {
	service       *notifications.ReminderManagement
	pushAvailable bool
}

func NewChoreReminderHandler(service *notifications.ReminderManagement, pushAvailable bool) *ChoreReminderHandler {
	return &ChoreReminderHandler{service: service, pushAvailable: pushAvailable}
}

func (c *ChoreReminderHandler) Settings(writer http.ResponseWriter, request *http.Request) {
	settings, err := c.service.Settings(request.Context())
	if err != nil {
		writeAPIError(writer, request, 500, "failed to load chore reminders", err)
		return
	}
	writeJSON(
		writer,
		200,
		choreRemindersResponse{
			Enabled:       settings.Enabled,
			Times:         settings.Times,
			Timezone:      settings.Timezone,
			PushAvailable: c.pushAvailable,
		},
	)
}

func (c *ChoreReminderHandler) Update(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Enabled bool     `json:"enabled"`
		Times   []string `json:"times"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if len(body.Times) != 2 || body.Times[0] == body.Times[1] {
		writeJSONError(writer, 400, "two distinct reminder times required")
		return
	}
	for _, clock := range body.Times {
		parsed, err := time.Parse("15:04", clock)
		if err != nil || parsed.Format("15:04") != clock {
			writeJSONError(writer, 400, "times must use HH:mm")
			return
		}
	}
	if body.Enabled && !c.pushAvailable {
		writeJSONError(writer, 503, "push notifications are not configured on the server")
		return
	}
	if err := c.service.SaveSettings(request.Context(), body.Enabled, body.Times); err != nil {
		writeAPIError(writer, request, 500, "failed to save chore reminders", err)
		return
	}
	c.Settings(writer, request)
}

func (c *ChoreReminderHandler) Register(writer http.ResponseWriter, request *http.Request) {
	device, ok := decodePushDevice(writer, request)
	if !ok {
		return
	}
	var bearer *string
	if authorization := request.Header.Get("Authorization"); strings.HasPrefix(authorization, "Bearer ") {
		value := strings.TrimPrefix(authorization, "Bearer ")
		bearer = &value
	}
	if err := c.service.Register(request.Context(), device, bearer); err != nil {
		if errors.Is(err, notifications.ErrDeviceOwnership) {
			writeJSONError(writer, 409, "device is registered to another user")
			return
		}
		// Do not log database errors here: constraint messages can contain device tokens.
		writeAPIError(writer, request, 500, "failed to register notification device", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (c *ChoreReminderHandler) Remove(writer http.ResponseWriter, request *http.Request) {
	if err := c.service.Remove(
		request.Context(),
		chi.URLParam(request, "id"),
		middleware.User(request.Context()).ID,
	); err != nil {
		writeAPIError(writer, request, 500, "failed to remove notification device", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

// decodePushDevice writes the response itself when the device is not valid.
func decodePushDevice(writer http.ResponseWriter, request *http.Request) (notifications.Device, bool) {
	var input struct {
		ID          string `json:"id"`
		Token       string `json:"token"`
		Environment string `json:"environment"`
	}
	if !decodeJSONBody(writer, request, &input) {
		return notifications.Device{}, false
	}
	device := notifications.Device{
		ID:          chi.URLParam(request, "id"),
		UserID:      middleware.User(request.Context()).ID,
		Token:       input.Token,
		Environment: input.Environment,
	}
	token, err := hex.DecodeString(device.Token)
	if len(device.ID) == 0 || len(device.ID) > 128 || err != nil || len(token) < 16 || len(token) > 256 ||
		(device.Environment != "sandbox" && device.Environment != "production") {
		writeJSONError(writer, 400, "valid device identifier, hexadecimal token, and push environment required")
		return notifications.Device{}, false
	}
	device.Token = hex.EncodeToString(token)
	return device, true
}
