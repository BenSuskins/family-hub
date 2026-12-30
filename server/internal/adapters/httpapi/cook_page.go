package httpapi

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	domain "github.com/bensuskins/family-hub/internal/domain/recipes"
	"github.com/go-chi/chi/v5"
)

//go:embed cook_page.html
var cookPageHTML string

var cookPage = template.Must(template.New("cook").Parse(cookPageHTML))

type recipeReader interface {
	Detail(context.Context, string) (recipeapp.SavedRecipe, error)
}

// CookPageHandler serves a recipe as a web page for screens that cannot run
// the app, such as Apple HomeView.
type CookPageHandler struct {
	recipes recipeReader
	images  *ImageHandler
	links   *recipeapp.CookLinks
}

func NewCookPageHandler(recipes recipeReader, images *ImageHandler, links *recipeapp.CookLinks) *CookPageHandler {
	return &CookPageHandler{recipes: recipes, images: images, links: links}
}

// CreateLink returns a path, because only the app knows the server's public address.
func (c *CookPageHandler) CreateLink(writer http.ResponseWriter, request *http.Request) {
	recipe, err := c.recipes.Detail(request.Context(), chi.URLParam(request, "id"))
	if errors.Is(err, recipeapp.ErrNotFound) {
		writeJSONError(writer, http.StatusNotFound, "recipe not found")
		return
	}
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
		return
	}
	code, expiresAt := c.links.Issue(recipe.ID)
	writeJSON(writer, http.StatusCreated, struct {
		Path      string    `json:"path"`
		ExpiresAt time.Time `json:"expiresAt"`
	}{"/cook/" + code, expiresAt})
}

func (c *CookPageHandler) Page(writer http.ResponseWriter, request *http.Request) {
	code := chi.URLParam(request, "code")
	recipeID, err := c.links.RecipeID(code)
	var recipe recipeapp.SavedRecipe
	if err == nil {
		recipe, err = c.recipes.Detail(request.Context(), recipeID)
	}
	switch {
	case errors.Is(err, recipeapp.ErrNotFound):
		writeCookPage(writer, request, http.StatusNotFound, cookPageData{})
	case err != nil:
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to load recipe", err)
	default:
		writeCookPage(
			writer,
			request,
			http.StatusOK,
			newCookPageData(recipe, requestOrigin(request)+"/cook/"+code+"/image"),
		)
	}
}

func (c *CookPageHandler) Image(writer http.ResponseWriter, request *http.Request) {
	recipeID, err := c.links.RecipeID(chi.URLParam(request, "code"))
	if err != nil {
		writeJSONError(writer, http.StatusNotFound, "recipe image not found")
		return
	}
	c.images.serveRecipeImage(writer, request, recipeID)
}

func writeCookPage(writer http.ResponseWriter, request *http.Request, status int, data cookPageData) {
	var page bytes.Buffer
	if err := cookPage.Execute(&page, data); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to show recipe", err)
		return
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "private, no-store")
	// The address opens the recipe, so do not send it to the original website.
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex")
	writer.WriteHeader(status)
	httpresponse.Write(writer, page.Bytes())
	if status >= http.StatusBadRequest {
		observability.LogFailure(request, status, "opening cooking page")
	}
}

// requestOrigin is the address the page was opened at. Recipe readers need a full address for the photo.
func requestOrigin(request *http.Request) string {
	scheme := "http"
	if request.TLS != nil || request.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + request.Host
}

type cookPageData struct {
	// Recipe is nil when the link has expired.
	Recipe      *schemaRecipe
	Ingredients []recipeapp.IngredientGroup
	Facts       []string
	ImageURL    string
	SourceURL   string
	SourceName  string
}

// schemaRecipe is https://schema.org/Recipe. HomeView builds its step-by-step
// view from it: https://webkit.org/blog/18608/safari-on-apple-homeview/
type schemaRecipe struct {
	Context      string       `json:"@context"`
	Type         string       `json:"@type"`
	Name         string       `json:"name"`
	Image        []string     `json:"image,omitempty"`
	PrepTime     string       `json:"prepTime,omitempty"`
	CookTime     string       `json:"cookTime,omitempty"`
	Yield        string       `json:"recipeYield,omitempty"`
	Ingredients  []string     `json:"recipeIngredient"`
	Instructions []schemaStep `json:"recipeInstructions"`
}

type schemaStep struct {
	Type string `json:"@type"`
	Text string `json:"text"`
}

func newCookPageData(recipe recipeapp.SavedRecipe, imageURL string) cookPageData {
	schema := &schemaRecipe{
		Context:      "https://schema.org",
		Type:         "Recipe",
		Name:         recipe.Title,
		Ingredients:  []string{},
		Instructions: []schemaStep{},
	}
	data := cookPageData{Recipe: schema, Ingredients: recipe.Ingredients}
	if recipe.HasImage {
		schema.Image = []string{imageURL}
		data.ImageURL = imageURL
	}
	if recipe.Servings != nil && *recipe.Servings > 0 {
		schema.Yield = fmt.Sprintf("%d servings", *recipe.Servings)
		if *recipe.Servings == 1 {
			schema.Yield = "1 serving"
		}
		data.Facts = append(data.Facts, schema.Yield)
	}
	if recipe.PrepTime != nil && *recipe.PrepTime != "" {
		schema.PrepTime = isoDuration(*recipe.PrepTime)
		data.Facts = append(data.Facts, "Prep "+*recipe.PrepTime)
	}
	if recipe.CookTime != nil && *recipe.CookTime != "" {
		schema.CookTime = isoDuration(*recipe.CookTime)
		data.Facts = append(data.Facts, "Cook "+*recipe.CookTime)
	}
	for _, group := range recipe.Ingredients {
		schema.Ingredients = append(schema.Ingredients, group.Items...)
	}
	for _, step := range recipe.Steps {
		schema.Instructions = append(schema.Instructions, schemaStep{Type: "HowToStep", Text: step})
	}
	if recipe.SourceURL != nil {
		if source, err := url.Parse(*recipe.SourceURL); err == nil && source.Host != "" {
			data.SourceURL, data.SourceName = source.String(), source.Hostname()
		}
	}
	return data
}

// isoDuration turns "1 hr 30 min" into "PT1H30M". It returns "" for text it cannot read.
func isoDuration(text string) string {
	seconds := domain.ParseStepDuration(text)
	if seconds == nil || *seconds < 60 {
		return ""
	}
	minutes := *seconds / 60
	result := "PT"
	if minutes >= 60 {
		result += fmt.Sprintf("%dH", minutes/60)
	}
	if minutes%60 > 0 {
		result += fmt.Sprintf("%dM", minutes%60)
	}
	return result
}
