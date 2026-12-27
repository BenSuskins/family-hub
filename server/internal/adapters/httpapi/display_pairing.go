package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
	"github.com/go-chi/chi/v5"
)

func validateDisplayCommutePreferences(preferences displayCommuteResponse) string {
	if preferences.TrainCount < 1 || preferences.TrainCount > 10 {
		return "train count must be from 1 to 10"
	}
	for _, schedule := range []displayScheduleResponse{preferences.ToWork, preferences.ToHome} {
		if problem := validateDisplaySchedule(schedule); problem != "" {
			return problem
		}
	}
	for _, station := range []string{preferences.HomeStationCode, preferences.WorkStationCode} {
		if station != "" && !isStationCode(station) {
			return "station codes must use three letters"
		}
	}
	if (preferences.ToWork.Enabled || preferences.ToHome.Enabled) &&
		(!isStationCode(preferences.HomeStationCode) || !isStationCode(preferences.WorkStationCode)) {
		return "valid home and work station codes are required to enable commute trains"
	}
	return ""
}

func isStationCode(value string) bool {
	return len(value) == 3 && strings.Trim(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

func validateDisplaySchedule(schedule displayScheduleResponse) string {
	if len(schedule.Weekdays) == 0 || len(schedule.Weekdays) > 7 {
		return "choose at least one commute day"
	}
	seen := map[int]bool{}
	for _, weekday := range schedule.Weekdays {
		if weekday < 1 || weekday > 7 || seen[weekday] {
			return "commute days are invalid"
		}
		seen[weekday] = true
	}
	_, startErr := time.Parse("15:04", schedule.Start)
	_, endErr := time.Parse("15:04", schedule.End)
	if startErr != nil || endErr != nil || schedule.Start == schedule.End {
		return "commute start and end times are invalid"
	}
	return ""
}

type DisplayPairingHandler struct {
	settings *displayapp.Settings
	pairing  *displayapp.Pairing
}

func NewDisplayPairingHandler(settings *displayapp.Settings, pairing *displayapp.Pairing) *DisplayPairingHandler {
	return &DisplayPairingHandler{settings: settings, pairing: pairing}
}

func (d *DisplayPairingHandler) CreateChallenge(writer http.ResponseWriter, request *http.Request) {
	challenge, err := d.pairing.Create(request.Context())
	if err != nil {
		if errors.Is(err, displayapp.ErrSecretGeneration) {
			writeAPIError(writer, request, http.StatusInternalServerError, "could not create pairing code", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "could not create pairing request", err)
		}
		return
	}
	writeJSON(
		writer,
		http.StatusCreated,
		map[string]any{"challengeId": challenge.ID, "pairingCode": challenge.Code, "expiresAt": challenge.ExpiresAt},
	)
}

func (d *DisplayPairingHandler) Approve(writer http.ResponseWriter, httpRequest *http.Request) {
	var request struct {
		PairingCode string `json:"pairingCode"`
		Name        string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, httpRequest.Body, 4096)).Decode(&request); err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid pairing request")
		return
	}
	name := strings.TrimSpace(request.Name)
	if len(name) < 1 || len(name) > 60 || len(request.PairingCode) != 64 {
		writeJSONError(writer, http.StatusBadRequest, "display name or pairing code is invalid")
		return
	}
	user := middleware.User(httpRequest.Context())
	err := d.pairing.Approve(httpRequest.Context(), chi.URLParam(httpRequest, "id"), request.PairingCode, name, user.ID)
	if errors.Is(err, displayapp.ErrPairingUnavailable) {
		writeJSONError(writer, http.StatusConflict, "pairing request expired or already used")
		return
	}
	if err != nil {
		writeAPIError(writer, httpRequest, http.StatusInternalServerError, "could not approve pairing request", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"status": "approved"})
}

func (d *DisplayPairingHandler) Claim(writer http.ResponseWriter, httpRequest *http.Request) {
	var request struct {
		PairingCode string `json:"pairingCode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, httpRequest.Body, 4096)).
		Decode(&request); err != nil ||
		len(request.PairingCode) != 64 {
		writeJSONError(writer, http.StatusBadRequest, "invalid pairing request")
		return
	}
	plainToken, err := d.pairing.Claim(httpRequest.Context(), chi.URLParam(httpRequest, "id"), request.PairingCode)
	if errors.Is(err, displayapp.ErrPairingUnavailable) {
		writeJSONError(writer, http.StatusConflict, "pairing request is not approved or has already been claimed")
		return
	}
	if err != nil {
		if errors.Is(err, displayapp.ErrSecretGeneration) {
			writeAPIError(
				writer,
				httpRequest,
				http.StatusInternalServerError,
				"could not create display credential",
				err,
			)
		} else {
			writeAPIError(
				writer,
				httpRequest,
				http.StatusInternalServerError,
				"could not complete display pairing",
				err,
			)
		}
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"token": plainToken})
}

func (d *DisplayPairingHandler) List(writer http.ResponseWriter, request *http.Request) {
	displays, err := d.settings.List(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load paired displays", err)
		return
	}
	responses := make([]displayResponse, 0, len(displays))
	for _, item := range displays {
		responses = append(responses, mapDisplay(item))
	}
	writeJSON(writer, http.StatusOK, responses)
}

func (d *DisplayPairingHandler) Revoke(writer http.ResponseWriter, request *http.Request) {
	if err := d.settings.Revoke(
		request.Context(),
		chi.URLParam(request, "id"),
	); errors.Is(
		err,
		displayapp.ErrDisplayNotFound,
	) {
		writeJSONError(writer, http.StatusNotFound, "display not found")
		return
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not revoke display", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

var displaySections = map[string]bool{
	"calendar":   true,
	"meals":      true,
	"chores":     true,
	"weather":    true,
	"departures": true,
	"trains":     true,
	"bins":       true,
	"shopping":   true,
	"inventory":  true,
}

func (d *DisplayPairingHandler) UpdateSections(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		EnabledSections []string `json:"enabledSections"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	seen := make(map[string]bool, len(body.EnabledSections))
	for _, section := range body.EnabledSections {
		if !displaySections[section] || seen[section] {
			writeJSONError(writer, http.StatusBadRequest, "display sections are invalid")
			return
		}
		seen[section] = true
	}
	if err := d.settings.UpdateSections(
		request.Context(),
		chi.URLParam(request, "id"),
		body.EnabledSections,
	); errors.Is(
		err,
		displayapp.ErrDisplayNotFound,
	) {
		writeJSONError(writer, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not update display settings", err)
	} else {
		writeJSON(writer, http.StatusOK, map[string][]string{"enabledSections": body.EnabledSections})
	}
}

func (d *DisplayPairingHandler) UpdateName(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if len(name) == 0 || len(name) > 60 {
		writeJSONError(writer, http.StatusBadRequest, "display name must be between 1 and 60 bytes")
		return
	}
	if err := d.settings.UpdateDetails(
		request.Context(),
		chi.URLParam(request, "id"),
		name,
	); errors.Is(
		err,
		displayapp.ErrDisplayNotFound,
	) {
		writeJSONError(writer, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not update display name", err)
	} else {
		writeJSON(writer, http.StatusOK, map[string]string{"name": name})
	}
}

func (d *DisplayPairingHandler) UpdateCommutePreferences(writer http.ResponseWriter, request *http.Request) {
	var preferences displayCommuteResponse
	if !decodeJSONBody(writer, request, &preferences) {
		return
	}
	if message := validateDisplayCommutePreferences(preferences); message != "" {
		writeJSONError(writer, http.StatusBadRequest, message)
		return
	}
	preferences.HomeStationCode = strings.ToUpper(strings.TrimSpace(preferences.HomeStationCode))
	preferences.WorkStationCode = strings.ToUpper(strings.TrimSpace(preferences.WorkStationCode))
	if err := d.settings.UpdateCommutePreferences(
		request.Context(),
		chi.URLParam(request, "id"),
		preferences.value(),
	); errors.Is(
		err,
		displayapp.ErrDisplayNotFound,
	) {
		writeJSONError(writer, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not update display commute settings", err)
	} else {
		writeJSON(writer, http.StatusOK, preferences)
	}
}

func (d *DisplayPairingHandler) CommutePreferences(writer http.ResponseWriter, request *http.Request) {
	display, err := d.settings.FindByTokenID(request.Context(), middleware.DisplayTokenID(request.Context()))
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load display commute settings", err)
		return
	}
	writeJSON(writer, http.StatusOK, displayCommuteResponseFor(display.CommutePreferences))
}

func (d *DisplayPairingHandler) AdminCommutePreferences(writer http.ResponseWriter, request *http.Request) {
	display, err := d.settings.FindByID(request.Context(), chi.URLParam(request, "id"))
	if errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(writer, http.StatusNotFound, "display not found")
		return
	}
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load display commute settings", err)
		return
	}
	writeJSON(writer, http.StatusOK, displayCommuteResponseFor(display.CommutePreferences))
}

func (d *DisplayPairingHandler) Settings(writer http.ResponseWriter, request *http.Request) {
	display, err := d.settings.FindByTokenID(request.Context(), middleware.DisplayTokenID(request.Context()))
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load display settings", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapDisplay(display))
}

type displayResponse struct {
	ID                 string                 `json:"id"`
	Name               string                 `json:"name"`
	PairedByUserID     string                 `json:"pairedByUserId"`
	CreatedAt          time.Time              `json:"createdAt"`
	EnabledSections    []string               `json:"enabledSections"`
	CommutePreferences displayCommuteResponse `json:"commutePreferences"`
}

func mapDisplay(item displayapp.Display) displayResponse {
	return displayResponse{
		ID:                 item.ID,
		Name:               item.Name,
		PairedByUserID:     item.PairedByUserID,
		CreatedAt:          item.CreatedAt,
		EnabledSections:    item.EnabledSections,
		CommutePreferences: displayCommuteResponseFor(item.CommutePreferences),
	}
}
