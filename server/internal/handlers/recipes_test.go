package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

const testImage = "data:image/png;base64,iVBORw0KGgo="

func (fixture apiFixture) addRecipe(t *testing.T, recipe recipeapp.SavedRecipe) recipeapp.SavedRecipe {
	t.Helper()
	recipe.CreatedByUserID = fixture.user.ID
	return assert.Must(fixture.recipes.Create(context.Background(), recipe))(t)
}

func getRecipeJSON(t *testing.T, seed recipeapp.SavedRecipe) recipeapp.SavedRecipe {
	t.Helper()
	api := newAPIFixture(t)
	created := api.addRecipe(t, seed)
	return decodeResponse[recipeapp.SavedRecipe](t, api.request(t, http.MethodGet, "/api/recipes/"+created.ID, "", http.StatusOK))
}

func TestListRecipes_API(t *testing.T) {
	api := newAPIFixture(t)
	response := api.request(t, http.MethodGet, "/api/recipes", "", http.StatusOK)
	if body := strings.TrimSpace(response.Body.String()); body != "[]" {
		t.Errorf("expected empty JSON array [], got %s", body)
	}

	api.addRecipe(t, recipeapp.SavedRecipe{
		Title:       "Timed Pasta",
		Steps:       []string{"Boil for 11 minutes"},
		Ingredients: []recipeapp.IngredientGroup{{Name: "Main", Items: nil}},
	})
	response = api.request(t, http.MethodGet, "/api/recipes", "", http.StatusOK)
	if strings.Contains(response.Body.String(), `"items":null`) {
		t.Error("ingredient items must be [] not null, which the iPhone app cannot decode")
	}
	recipes := decodeResponse[[]recipeapp.SavedRecipe](t, response)
	if len(recipes) != 1 || recipes[0].Title != "Timed Pasta" {
		t.Fatalf("unexpected recipes: %+v", recipes)
	}
	// The list leaves out steps, so there is nothing to align durations with.
	if recipes[0].StepDurations != nil {
		t.Errorf("got %v, want no durations in the list", recipes[0].StepDurations)
	}
}

func TestRecipe_API_NotFound(t *testing.T) {
	api := newAPIFixture(t)
	api.request(t, http.MethodGet, "/api/recipes/nonexistent", "", http.StatusNotFound)
	api.request(t, http.MethodPut, "/api/recipes/nonexistent", `{"title":"Nope"}`, http.StatusNotFound)
}

// Recipes predating the steps column keep their method in Instructions. The API
// splits that blob into steps so those recipes work on iPhone and Apple Watch.
func TestGetRecipe_API_FallsBackToInstructions(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title:        "Legacy Stew",
		Instructions: "Brown the beef\nAdd stock\nSimmer for 90 minutes",
	})

	want := []string{"Brown the beef", "Add stock", "Simmer for 90 minutes"}
	if len(recipe.Steps) != len(want) {
		t.Fatalf("got %d steps %q, want %d", len(recipe.Steps), recipe.Steps, len(want))
	}
	for i := range want {
		if recipe.Steps[i] != want[i] {
			t.Errorf("step %d = %q, want %q", i, recipe.Steps[i], want[i])
		}
	}
}

func TestGetRecipe_API_DoesNotOverrideRealSteps(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title:        "Modern Stew",
		Instructions: "ignore me\nand me",
		Steps:        []string{"Brown the beef"},
	})

	if len(recipe.Steps) != 1 || recipe.Steps[0] != "Brown the beef" {
		t.Errorf("got steps %q, want the stored steps to win", recipe.Steps)
	}
}

func TestGetRecipe_API_PopulatesStepDurations(t *testing.T) {
	recipe := getRecipeJSON(t, recipeapp.SavedRecipe{
		Title: "Timed Pasta",
		Steps: []string{"Chop the garlic", "Boil for 11 minutes", "Serve"},
	})

	if len(recipe.StepDurations) != 3 {
		t.Fatalf("got %d durations, want 3 aligned with steps", len(recipe.StepDurations))
	}
	if recipe.StepDurations[0] != nil {
		t.Errorf("step 0 got a %d second timer, want none", *recipe.StepDurations[0])
	}
	if recipe.StepDurations[1] == nil || *recipe.StepDurations[1] != 660 {
		t.Errorf("step 1 got %v, want a 660 second timer", recipe.StepDurations[1])
	}
	if recipe.StepDurations[2] != nil {
		t.Errorf("step 2 got a %d second timer, want none", *recipe.StepDurations[2])
	}
}

func TestCreateRecipe_API(t *testing.T) {
	api := newAPIFixture(t)
	response := api.request(t, http.MethodPost, "/api/recipes",
		`{"title":"Pasta Carbonara","steps":["Boil pasta","Mix eggs"],"ingredients":[{"name":"Main","items":["pasta","eggs"]}],"mealType":"dinner","servings":4,"prepTime":"10 min","cookTime":"20 min","sourceURL":"https://example.com"}`,
		http.StatusCreated)

	recipe := decodeResponse[recipeapp.SavedRecipe](t, response)
	if recipe.Title != "Pasta Carbonara" {
		t.Errorf("expected title Pasta Carbonara, got %s", recipe.Title)
	}
	if recipe.MealType == nil || string(*recipe.MealType) != "dinner" {
		t.Errorf("expected mealType dinner, got %v", recipe.MealType)
	}
	if recipe.Servings == nil || *recipe.Servings != 4 {
		t.Errorf("expected servings 4, got %v", recipe.Servings)
	}
	if len(recipe.Steps) != 2 {
		t.Errorf("expected 2 steps, got %d", len(recipe.Steps))
	}

	api.request(t, http.MethodPost, "/api/recipes", `{"steps":["step 1"]}`, http.StatusBadRequest)
}

func TestCreateRecipe_API_WithImage(t *testing.T) {
	api := newAPIFixture(t)
	response := api.request(t, http.MethodPost, "/api/recipes", `{"title":"Photo Recipe","imageData":"`+testImage+`"}`, http.StatusCreated)

	recipe := decodeResponse[recipeapp.SavedRecipe](t, response)
	if !recipe.HasImage {
		t.Error("expected HasImage to be true after uploading image data")
	}
	imageData := assert.Must(api.recipes.FindImageData(context.Background(), recipe.ID))(t)
	if imageData != testImage {
		t.Errorf("expected stored image data URI, got %q", imageData)
	}
}

func TestUpdateRecipe_API(t *testing.T) {
	api := newAPIFixture(t)
	path := "/api/recipes/" + api.addRecipe(t, recipeapp.SavedRecipe{Title: "Old Title"}).ID
	update := func(body string) recipeapp.SavedRecipe {
		t.Helper()
		return decodeResponse[recipeapp.SavedRecipe](t, api.request(t, http.MethodPut, path, body, http.StatusOK))
	}

	recipe := update(`{"title":"New Title","steps":["step 1"],"servings":2,"prepTime":"5 min"}`)
	if recipe.Title != "New Title" {
		t.Errorf("expected title New Title, got %s", recipe.Title)
	}
	if recipe.Servings == nil || *recipe.Servings != 2 {
		t.Errorf("expected servings 2, got %v", recipe.Servings)
	}
	if !update(`{"title":"New Title","imageData":"` + testImage + `"}`).HasImage {
		t.Error("expected HasImage true after setting image")
	}
	if update(`{"title":"New Title","imageData":""}`).HasImage {
		t.Error("expected HasImage false after clearing image")
	}
}
