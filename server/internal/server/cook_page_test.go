package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

const cookRecipe = `{"title":"Mum's </script> curry","servings":4,"prepTime":"15 mins","cookTime":"1 hr 20 min",` +
	`"sourceURL":"https://example.com/curry","steps":["Fry the onions for 5 minutes","Add the rest"],` +
	`"ingredients":[{"name":"Base","items":["2 onions"]},{"name":"Sauce","items":["1 tin tomatoes"]}]}`

// openAsHomeView requests a page the way a signed-out browser behind the proxy does.
func openAsHomeView(fixture *contractFixture, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "http://hub.example.com"+path, nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	fixture.application.router.ServeHTTP(response, request)
	return response
}

func TestCookPageGivesHomeViewTheRecipeSteps(t *testing.T) {
	fixture := newContractFixture(t)
	var recipe struct{ ID string }
	created := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/recipes", "member", cookRecipe, true)
	assert.NoError(t, json.Unmarshal(created.Body.Bytes(), &recipe))
	image := "data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw=="
	assert.NoError(t, sqlite.NewRecipeRepository(fixture.database).UpdateImage(context.Background(), recipe.ID, image))

	var link struct{ Path string }
	issued := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/recipes/"+recipe.ID+"/cook-link", "member", "", true)
	assert.NoError(t, json.Unmarshal(issued.Body.Bytes(), &link))

	page := openAsHomeView(fixture, link.Path)
	if page.Code != http.StatusOK || page.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
		page.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("got %d %v", page.Code, page.Header())
	}
	scripts := regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`).FindAllStringSubmatch(page.Body.String(), -1)
	if len(scripts) != 1 {
		t.Fatalf("found %d recipes in %s", len(scripts), page.Body.String())
	}
	var got map[string]any
	assert.NoError(t, json.Unmarshal([]byte(scripts[0][1]), &got))
	step := func(text string) map[string]any { return map[string]any{"@type": "HowToStep", "text": text} }
	want := map[string]any{
		"@context": "https://schema.org", "@type": "Recipe", "name": "Mum's </script> curry",
		"image":    []any{"https://hub.example.com" + link.Path + "/image"},
		"prepTime": "PT15M", "cookTime": "PT1H20M", "recipeYield": "4 servings",
		"recipeIngredient":   []any{"2 onions", "1 tin tomatoes"},
		"recipeInstructions": []any{step("Fry the onions for 5 minutes"), step("Add the rest")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recipe data = %v\nwant %v", got, want)
	}
	photo := openAsHomeView(fixture, link.Path+"/image")
	if photo.Code != http.StatusOK || photo.Header().Get("Content-Type") != "image/gif" {
		t.Errorf("photo: %d %v", photo.Code, photo.Header())
	}

	fixture.expect(t, http.StatusNoContent, http.MethodDelete, "/api/recipes/"+recipe.ID, "member", "", true)
	if deleted := openAsHomeView(fixture, link.Path); deleted.Code != http.StatusNotFound {
		t.Errorf("deleted recipe: %d", deleted.Code)
	}
}

func TestCookPageRefusesUnknownLinks(t *testing.T) {
	fixture := newContractFixture(t)
	fixture.expect(t, http.StatusNotFound, http.MethodPost, "/api/recipes/missing/cook-link", "member", "", true)
	page := openAsHomeView(fixture, "/cook/made-up")
	if page.Code != http.StatusNotFound || !strings.Contains(page.Body.String(), "This recipe link has expired") {
		t.Errorf("got %d %s", page.Code, page.Body.String())
	}
	if image := openAsHomeView(fixture, "/cook/made-up/image"); image.Code != http.StatusNotFound {
		t.Errorf("image: %d", image.Code)
	}
}
