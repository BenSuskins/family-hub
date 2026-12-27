package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/go-chi/chi/v5"
)

func (a *APIHandler) ListRecipes(writer http.ResponseWriter, request *http.Request) {
	items, err := a.recipes.List(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipes", err)
		return
	}
	responses := make([]recipeResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, mapRecipeResponse(item))
	}
	writeJSON(writer, http.StatusOK, responses)
}

func (a *APIHandler) GetRecipe(writer http.ResponseWriter, request *http.Request) {
	item, err := a.recipes.Detail(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		if errors.Is(err, recipeapp.ErrNotFound) {
			writeJSONError(writer, http.StatusNotFound, "recipe not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mapRecipeResponse(item))
}

func (a *APIHandler) CreateRecipe(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.User(ctx)

	var body recipeRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Title == "" {
		writeJSONError(writer, http.StatusBadRequest, "title is required")
		return
	}
	recipe := body.recipe()
	recipe.CreatedByUserID = user.ID
	created, err := a.recipes.Create(ctx, recipe, body.ImageData)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to create recipe", err)
		return
	}
	if created.ImageError != nil {
		slog.Error("saving recipe image via API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusCreated, "error", created.ImageError)
	}
	writeJSON(writer, http.StatusCreated, mapRecipeResponse(created.Recipe))
}

func (a *APIHandler) ExtractRecipe(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.URL == "" {
		writeJSONError(writer, http.StatusBadRequest, "url is required")
		return
	}

	recipe, err := a.recipeExtractor.Import(request.Context(), body.URL)
	if err != nil {
		slog.Error("extracting recipe", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusUnprocessableEntity, "error_type", fmt.Sprintf("%T", err))
		writeJSONError(writer, http.StatusUnprocessableEntity, "failed to extract recipe from URL")
		return
	}

	writeJSON(writer, http.StatusOK, struct {
		Title       string   `json:"title"`
		Ingredients []string `json:"ingredients"`
		Steps       []string `json:"steps"`
		PrepTime    string   `json:"prepTime,omitempty"`
		CookTime    string   `json:"cookTime,omitempty"`
		Servings    *int     `json:"servings,omitempty"`
		ImageURL    string   `json:"imageURL,omitempty"`
	}{recipe.Title, recipe.Ingredients, recipe.Steps, recipe.PrepTime, recipe.CookTime, recipe.Servings, recipe.ImageURL})
}

func (a *APIHandler) UpdateRecipe(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	recipeID := chi.URLParam(request, "id")
	existing, err := a.recipes.PrepareUpdate(ctx, recipeID)
	if err != nil {
		if errors.Is(err, recipeapp.ErrNotFound) {
			writeJSONError(writer, http.StatusNotFound, "recipe not found")
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
		}
		return
	}
	var body recipeRequest
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Title == "" {
		writeJSONError(writer, http.StatusBadRequest, "title is required")
		return
	}
	updated, err := a.recipes.Update(ctx, existing, body.recipe(), body.ImageData)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to update recipe", err)
		return
	}
	if updated.ImageError != nil {
		message := "updating recipe image via API"
		if body.ImageData != nil && *body.ImageData == "" {
			message = "clearing recipe image via API"
		}
		slog.Error(message, "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", updated.ImageError)
	}
	response := mapRecipeResponse(updated.Recipe)
	if updated.ReloadFallback {
		normalizeLegacyRecipeFallback(&response)
	}
	writeJSON(writer, http.StatusOK, response)
}

func (a *APIHandler) DeleteRecipe(writer http.ResponseWriter, request *http.Request) {
	result, err := a.recipes.Delete(request.Context(), chi.URLParam(request, "id"))
	if result.MealUnlinkError != nil {
		slog.Error("clearing recipe from meal plans via API", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusNoContent, "error", result.MealUnlinkError)
	}
	if err != nil {
		writeRecipeDeleteError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func writeRecipeDeleteError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, recipeapp.ErrNotFound):
		writeJSONError(writer, http.StatusNotFound, "recipe not found")
	case errors.Is(err, recipeapp.ErrLookup):
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete recipe", err)
	}
}
