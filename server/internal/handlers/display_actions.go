package handlers

import (
	"errors"
	"net/http"
	"strings"

	userapp "github.com/bensuskins/family-hub/internal/application/users"

	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
)

type displayPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (handler *APIHandler) ListDisplayPeople(writer http.ResponseWriter, request *http.Request) {
	users, err := handler.users.List(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not load household members", err)
		return
	}
	people := make([]displayPerson, 0, len(users))
	for _, user := range users {
		people = append(people, displayPerson{ID: user.ID, Name: user.Name})
	}
	writeJSON(writer, http.StatusOK, people)
}

func (handler *APIHandler) CompleteDisplayChore(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		UserID string `json:"userID"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.UserID == "" {
		writeJSONError(writer, http.StatusBadRequest, "a household member is required")
		return
	}
	if _, err := handler.users.Find(request.Context(), body.UserID); errors.Is(err, userapp.ErrNotFound) {
		writeJSONError(writer, http.StatusBadRequest, "choose a current household member")
		return
	} else if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "could not verify household member", err)
		return
	}
	handler.completeChore(writer, request, body.UserID)
}

func (handler *APIHandler) SaveDisplayMeal(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Date     string `json:"date"`
		MealType string `json:"mealType"`
		Name     string `json:"name"`
		RecipeID string `json:"recipeID"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	meal := mealapp.Meal{Date: body.Date, MealType: mealapp.Type(body.MealType), Name: strings.TrimSpace(body.Name)}
	if body.RecipeID != "" {
		meal.RecipeID = &body.RecipeID
	}
	if meal.Date == "" || meal.Name == "" {
		writeJSONError(writer, http.StatusBadRequest, "date, mealType, and name are required")
		return
	}
	if meal.MealType != mealapp.Breakfast && meal.MealType != mealapp.Lunch && meal.MealType != mealapp.Dinner {
		writeJSONError(writer, http.StatusBadRequest, "mealType must be breakfast, lunch, or dinner")
		return
	}
	handler.saveMeal(writer, request, meal)
}
