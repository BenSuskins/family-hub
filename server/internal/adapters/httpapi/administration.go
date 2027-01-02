package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	householdapp "github.com/bensuskins/family-hub/internal/application/household"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/go-chi/chi/v5"
)

func (a *APIHandler) ExchangeToken(writer http.ResponseWriter, request *http.Request) {
	authHeader := request.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		httpresponse.Refuse(writer, request, http.StatusUnauthorized, "missing bearer token")
		return
	}
	result, err := a.identity.Exchange(
		request.Context(),
		strings.TrimPrefix(authHeader, "Bearer "),
		request.URL.Query().Get("client"),
	)
	if err != nil {
		switch {
		case errors.Is(err, identityapp.ErrInvalidToken):
			httpresponse.Refuse(writer, request, http.StatusUnauthorized, "invalid token")
		case errors.Is(err, identityapp.ErrProviderRequest):
			writeAPIError(writer, request, http.StatusInternalServerError, "internal error", err)
		case errors.Is(err, identityapp.ErrProviderUnavailable):
			writeAPIError(writer, request, http.StatusBadGateway, "identity provider unavailable", err)
		case errors.Is(err, identityapp.ErrProviderResponse):
			writeAPIError(writer, request, http.StatusBadGateway, "invalid identity provider response", err)
		case errors.Is(err, identityapp.ErrLookup):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to look up user", err)
		case errors.Is(err, identityapp.ErrCount):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to determine user role", err)
		case errors.Is(err, identityapp.ErrCreateUser):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to create user", err)
		case errors.Is(err, identityapp.ErrReplaceToken):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to replace client token", err)
		case errors.Is(err, identityapp.ErrGenerateToken):
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to generate token", err)
		default:
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to create token", err)
		}
		return
	}
	writeJSON(
		writer,
		http.StatusOK,
		map[string]interface{}{"token": result.Token, "user": mapIdentityUser(result.User)},
	)
}

func (a *APIHandler) Me(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)
	writeJSON(writer, http.StatusOK, user)
}

func (a *APIHandler) ListUsers(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	users, err := a.users.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load users", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapUsers(users))
}

func (a *APIHandler) GetUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user, err := a.users.Find(ctx, chi.URLParam(request, "id"))
	if err != nil {
		writeJSONError(writer, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(user))
}

func (a *APIHandler) ListCategories(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categories, err := a.categories.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load categories", err)
		return
	}
	writeJSON(writer, http.StatusOK, mapCategories(categories))
}

func (a *APIHandler) CreateToken(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	var name string
	if ct := request.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		var body struct {
			Name string `json:"name"`
		}
		if !decodeJSONBody(writer, request, &body) {
			return
		}
		name = body.Name
	} else {
		name = request.FormValue("name")
	}
	if name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := a.tokens.Create(ctx, name, user.ID)
	if err != nil {
		message := "failed to create token"
		if errors.Is(err, identityapp.ErrGenerateToken) {
			message = "failed to generate token"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(
		writer,
		http.StatusCreated,
		map[string]interface{}{"id": created.ID, "name": created.Name, "token": created.Token},
	)
}

func (a *APIHandler) DeleteToken(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	id := chi.URLParam(request, "id")

	if err := a.tokens.Delete(ctx, id); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete token", err)
		return
	}

	writer.WriteHeader(http.StatusOK)
}

func (a *APIHandler) UploadAvatar(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	request.Body = http.MaxBytesReader(writer, request.Body, maxAvatarBytes+64*1024)
	if err := request.ParseMultipartForm(maxAvatarBytes + 1024); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "image exceeds size limit")
			return
		}
		writeJSONError(writer, http.StatusBadRequest, "failed to parse form")
		return
	}

	imageBytes, contentType, ok := readUploadedImage(writer, request, "avatar", maxAvatarBytes)
	if !ok {
		return
	}

	dataURI := encodeDataURI(contentType, imageBytes)
	updated, err := a.users.SaveAvatar(ctx, user.ID, dataURI)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to save avatar", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (a *APIHandler) DeleteAvatar(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	if err := a.users.RemoveAvatar(ctx, user.ID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to remove avatar", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (a *APIHandler) PromoteUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	userID := chi.URLParam(request, "id")

	updated, err := a.users.ChangeRole(ctx, userID, userapp.RoleAdmin)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to promote user", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (a *APIHandler) DemoteUser(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	userID := chi.URLParam(request, "id")

	updated, err := a.users.ChangeRole(ctx, userID, userapp.RoleMember)
	if err != nil {
		if errors.Is(err, userapp.ErrReload) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to reload user", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to demote user", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapUser(updated))
}

func (a *APIHandler) GetSettings(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	settings, err := a.generalSettings.GeneralSettings(ctx)
	if err != nil {
		message := "failed to load family name setting"
		if errors.Is(err, householdapp.ErrMealWeekSetting) {
			message = "failed to load meal week setting"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(
		writer,
		http.StatusOK,
		map[string]string{"meal_week_start": settings.MealWeekStart, "family_name": settings.FamilyName},
	)
}

func (a *APIHandler) PatchSettings(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	var body map[string]json.RawMessage
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	updates := make(map[string]string)
	for _, key := range []string{householdapp.FamilyNameKey, householdapp.MealWeekStartKey} {
		if raw, supplied := body[key]; supplied {
			var value string
			if err := json.Unmarshal(
				raw,
				&value,
			); err != nil || value == "" ||
				(key == householdapp.MealWeekStartKey && !householdapp.ValidMealWeekStart(value)) {
				writeJSONError(writer, http.StatusBadRequest, "invalid "+key)
				return
			}
			updates[key] = value
		}
	}
	if len(updates) == 0 {
		writeJSONError(writer, http.StatusBadRequest, "at least one setting is required")
		return
	}
	if err := a.generalSettings.UpdateGeneralSettings(ctx, updates); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update settings", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (a *APIHandler) CreateCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	created, err := a.categories.Create(ctx, body.Name, user.ID)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create category", err)
		return
	}
	writeJSON(writer, http.StatusCreated, mapCategory(created))
}

func (a *APIHandler) UpdateCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categoryID := chi.URLParam(request, "id")

	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "name is required")
		return
	}

	category, err := a.categories.Update(ctx, categoryID, body.Name)
	if err != nil {
		message := "failed to update category"
		if errors.Is(err, categoryapp.ErrReload) {
			message = "failed to reload category"
		}
		writeAPIError(writer, request, http.StatusInternalServerError, message, err)
		return
	}
	writeJSON(writer, http.StatusOK, mapCategory(category))
}

func (a *APIHandler) DeleteCategory(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	categoryID := chi.URLParam(request, "id")

	if err := a.categories.Delete(ctx, categoryID); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete category", err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (a *APIHandler) ListTokens(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	tokens, err := a.tokens.List(ctx)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load tokens", err)
		return
	}
	if tokens == nil {
		tokens = []identityapp.TokenRecord{}
	}
	writeJSON(writer, http.StatusOK, mapTokens(tokens))
}
