package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
)

func (handler *APIHandler) ListMeals(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	weekParam := request.URL.Query().Get("week")
	if weekParam == "" {
		weekParam = time.Now().Format(DateFormat)
	}

	weekStart, err := time.Parse(DateFormat, weekParam)
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid week format, use YYYY-MM-DD")
		return
	}

	weekEnd := weekStart.AddDate(0, 0, 6)

	meals, err := handler.mealService.FindAll(ctx, mealapp.Filter{
		DateFrom: weekStart.Format(DateFormat),
		DateTo:   weekEnd.Format(DateFormat),
	})
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load meals", err)
		return
	}
	if meals == nil {
		meals = []mealapp.Meal{}
	}

	writeJSON(writer, http.StatusOK, mealResponses(meals))
}

func (handler *APIHandler) SaveMeal(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	user := middleware.GetUser(ctx)

	var body struct {
		Date     string `json:"date"`
		MealType string `json:"mealType"`
		Name     string `json:"name"`
		RecipeID string `json:"recipeID,omitempty"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}

	if body.Date == "" || body.MealType == "" || body.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "date, mealType, and name are required")
		return
	}

	meal := mealapp.Meal{
		Date:            body.Date,
		MealType:        mealapp.Type(body.MealType),
		Name:            body.Name,
		CreatedByUserID: user.ID,
	}
	if body.RecipeID != "" {
		meal.RecipeID = &body.RecipeID
	}

	handler.saveMeal(writer, request, meal)
}

func (handler *APIHandler) saveMeal(writer http.ResponseWriter, request *http.Request, meal mealapp.Meal) {
	saved, err := handler.mealService.Save(request.Context(), meal)
	if err != nil {
		if errors.Is(err, mealapp.ErrSave) {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to save meal", err)
		} else {
			writeAPIError(writer, request, http.StatusInternalServerError, "failed to retrieve saved meal", err)
		}
		return
	}
	writeJSON(writer, http.StatusOK, mealResponseFor(saved))
}

func (handler *APIHandler) DeleteMeal(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	date := request.URL.Query().Get("date")
	mealType := request.URL.Query().Get("mealType")

	if date == "" || mealType == "" {
		writeJSONError(writer, http.StatusBadRequest, "date and mealType query params are required")
		return
	}

	if err := handler.mealService.Delete(ctx, date, mealapp.Type(mealType)); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to delete meal", err)
		return
	}

	writer.WriteHeader(http.StatusNoContent)
}
