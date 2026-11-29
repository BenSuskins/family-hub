package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	displayapp "github.com/bensuskins/family-hub/internal/application/displays"

	"github.com/bensuskins/family-hub/internal/middleware"
	"github.com/bensuskins/family-hub/internal/models"
	"github.com/go-chi/chi/v5"
)

func validateDisplayCommutePreferences(preferences displayCommuteResponse) string {
	if preferences.TrainCount < 1 || preferences.TrainCount > 10 {
		return "train count must be from 1 to 10"
	}
	for _, schedule := range []displayScheduleResponse{preferences.ToWork, preferences.ToHome} {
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
	}
	for _, station := range []string{preferences.HomeStationCode, preferences.WorkStationCode} {
		if station != "" && !models.IsDisplayStationCode(station) {
			return "station codes must use three letters"
		}
	}
	if (preferences.ToWork.Enabled || preferences.ToHome.Enabled) && (!models.IsDisplayStationCode(preferences.HomeStationCode) || !models.IsDisplayStationCode(preferences.WorkStationCode)) {
		return "valid home and work station codes are required to enable commute trains"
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

func (handler *DisplayPairingHandler) CreateChallenge(w http.ResponseWriter, r *http.Request) {
	challenge, err := handler.pairing.Create(r.Context())
	if err != nil {
		if errors.Is(err, displayapp.ErrSecretGeneration) {
			writeAPIError(w, r, http.StatusInternalServerError, "could not create pairing code", err)
		} else {
			writeAPIError(w, r, http.StatusInternalServerError, "could not create pairing request", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"challengeId": challenge.ID, "pairingCode": challenge.Code, "expiresAt": challenge.ExpiresAt})
}

func (handler *DisplayPairingHandler) Approve(w http.ResponseWriter, r *http.Request) {
	var request struct {
		PairingCode string `json:"pairingCode"`
		Name        string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid pairing request")
		return
	}
	name := strings.TrimSpace(request.Name)
	if len(name) < 1 || len(name) > 60 || len(request.PairingCode) != 64 {
		writeJSONError(w, http.StatusBadRequest, "display name or pairing code is invalid")
		return
	}
	user := middleware.GetUser(r.Context())
	err := handler.pairing.Approve(r.Context(), chi.URLParam(r, "id"), request.PairingCode, name, user.ID)
	if errors.Is(err, displayapp.ErrPairingUnavailable) {
		writeJSONError(w, http.StatusConflict, "pairing request expired or already used")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not approve pairing request", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (handler *DisplayPairingHandler) Claim(w http.ResponseWriter, r *http.Request) {
	var request struct {
		PairingCode string `json:"pairingCode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil || len(request.PairingCode) != 64 {
		writeJSONError(w, http.StatusBadRequest, "invalid pairing request")
		return
	}
	plainToken, err := handler.pairing.Claim(r.Context(), chi.URLParam(r, "id"), request.PairingCode)
	if errors.Is(err, displayapp.ErrPairingUnavailable) {
		writeJSONError(w, http.StatusConflict, "pairing request is not approved or has already been claimed")
		return
	}
	if err != nil {
		if errors.Is(err, displayapp.ErrSecretGeneration) {
			writeAPIError(w, r, http.StatusInternalServerError, "could not create display credential", err)
		} else {
			writeAPIError(w, r, http.StatusInternalServerError, "could not complete display pairing", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": plainToken})
}

func (handler *DisplayPairingHandler) List(w http.ResponseWriter, r *http.Request) {
	displays, err := handler.settings.List(r.Context())
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not load paired displays", err)
		return
	}
	responses := make([]displayResponse, 0, len(displays))
	for _, item := range displays {
		responses = append(responses, mapDisplay(item))
	}
	writeJSON(w, http.StatusOK, responses)
}

func (handler *DisplayPairingHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if err := handler.settings.Revoke(r.Context(), chi.URLParam(r, "id")); errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(w, http.StatusNotFound, "display not found")
		return
	} else if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not revoke display", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var displaySections = map[string]bool{"calendar": true, "meals": true, "chores": true, "weather": true, "departures": true, "trains": true, "bins": true, "shopping": true, "inventory": true}

func (handler *DisplayPairingHandler) UpdateSections(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EnabledSections []string `json:"enabledSections"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	seen := make(map[string]bool, len(body.EnabledSections))
	for _, section := range body.EnabledSections {
		if !displaySections[section] || seen[section] {
			writeJSONError(w, http.StatusBadRequest, "display sections are invalid")
			return
		}
		seen[section] = true
	}
	if err := handler.settings.UpdateSections(r.Context(), chi.URLParam(r, "id"), body.EnabledSections); errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(w, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not update display settings", err)
	} else {
		writeJSON(w, http.StatusOK, map[string][]string{"enabledSections": body.EnabledSections})
	}
}

func (handler *DisplayPairingHandler) UpdateName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if len(name) == 0 || len(name) > 60 {
		writeJSONError(w, http.StatusBadRequest, "display name must be between 1 and 60 bytes")
		return
	}
	if err := handler.settings.UpdateDetails(r.Context(), chi.URLParam(r, "id"), name); errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(w, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not update display name", err)
	} else {
		writeJSON(w, http.StatusOK, map[string]string{"name": name})
	}
}

func (handler *DisplayPairingHandler) UpdateCommutePreferences(w http.ResponseWriter, r *http.Request) {
	var preferences displayCommuteResponse
	if !decodeJSONBody(w, r, &preferences) {
		return
	}
	if message := validateDisplayCommutePreferences(preferences); message != "" {
		writeJSONError(w, http.StatusBadRequest, message)
		return
	}
	preferences.HomeStationCode = models.NormalizeDisplayStationCode(preferences.HomeStationCode)
	preferences.WorkStationCode = models.NormalizeDisplayStationCode(preferences.WorkStationCode)
	if err := handler.settings.UpdateCommutePreferences(r.Context(), chi.URLParam(r, "id"), preferences.value()); errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(w, http.StatusNotFound, "display not found")
	} else if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not update display commute settings", err)
	} else {
		writeJSON(w, http.StatusOK, preferences)
	}
}

func (handler *DisplayPairingHandler) CommutePreferences(w http.ResponseWriter, r *http.Request) {
	display, err := handler.settings.FindByTokenID(r.Context(), middleware.GetDisplayTokenID(r.Context()))
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not load display commute settings", err)
		return
	}
	writeJSON(w, http.StatusOK, displayCommuteResponseFor(display.CommutePreferences))
}

func (handler *DisplayPairingHandler) AdminCommutePreferences(w http.ResponseWriter, r *http.Request) {
	display, err := handler.settings.FindByID(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, displayapp.ErrDisplayNotFound) {
		writeJSONError(w, http.StatusNotFound, "display not found")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not load display commute settings", err)
		return
	}
	writeJSON(w, http.StatusOK, displayCommuteResponseFor(display.CommutePreferences))
}

func (handler *DisplayPairingHandler) Settings(w http.ResponseWriter, r *http.Request) {
	display, err := handler.settings.FindByTokenID(r.Context(), middleware.GetDisplayTokenID(r.Context()))
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "could not load display settings", err)
		return
	}
	writeJSON(w, http.StatusOK, mapDisplay(display))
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
	return displayResponse{ID: item.ID, Name: item.Name, PairedByUserID: item.PairedByUserID, CreatedAt: item.CreatedAt, EnabledSections: item.EnabledSections, CommutePreferences: displayCommuteResponseFor(item.CommutePreferences)}
}
