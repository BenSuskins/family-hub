package recipeimport

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

type Extractor struct {
	client              *http.Client
	validateURL         func(context.Context, string) error
	oembedProviders     map[string]string
	captionEmbedOrigins map[string]string
}

// NewExtractor accepts a client that must enforce the same private-network
// and redirect protections as NewSafeHTTPClient. A nil client uses a safe default.
func NewExtractor(client *http.Client) *Extractor {
	if client == nil {
		client = safehttp.NewClient(15 * time.Second)
	}
	return &Extractor{
		client:              client,
		validateURL:         safehttp.ValidateExternalURL,
		oembedProviders:     defaultOEmbedProviders(),
		captionEmbedOrigins: defaultCaptionEmbedOrigins(),
	}
}

func (e *Extractor) fetchDocument(ctx context.Context, rawURL string) (*goquery.Document, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, rawURL, fmt.Errorf("creating request: %w", err)
	}
	request.Header.Set("User-Agent", userAgentForURL(rawURL))
	request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	request.Header.Set("Accept-Language", "en-GB,en;q=0.9")

	response, err := e.client.Do(request)
	if err != nil {
		return nil, rawURL, fmt.Errorf("fetching URL: %w", err)
	}
	defer cleanup.Close(response.Body)

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, rawURL, fmt.Errorf("unexpected status %d", response.StatusCode)
	}

	finalURL := rawURL
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}

	limitedBody := io.LimitReader(response.Body, 5*1024*1024)
	document, err := goquery.NewDocumentFromReader(limitedBody)
	if err != nil {
		return nil, finalURL, fmt.Errorf("parsing HTML: %w", err)
	}

	return document, finalURL, nil
}

func (e *Extractor) extractViaOEmbedFor(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	endpoint, ok := e.oembedEndpointFor(rawURL)
	if !ok {
		return recipeapp.Recipe{}, false
	}
	return e.extractViaOEmbed(ctx, endpoint, rawURL)
}

func extractStructuredRecipe(document *goquery.Document) (recipeapp.Recipe, bool) {
	if recipe, found := extractFromJSONLD(document); found {
		return recipe, true
	}
	if recipe, found := extractFromMicrodata(document); found {
		return recipe, true
	}
	return recipeapp.Recipe{}, false
}

func extractFromJSONLD(document *goquery.Document) (recipeapp.Recipe, bool) {
	for _, raw := range jsonLDValues(document) {
		if recipeMap, found := findRecipeObject(raw); found {
			return parseRecipeMap(recipeMap), true
		}
	}
	return recipeapp.Recipe{}, false
}

// jsonLDValues decodes every JSON-LD script in the page, leaving out invalid ones.
func jsonLDValues(document *goquery.Document) []any {
	var values []any
	for _, script := range document.Find(`script[type="application/ld+json"]`).EachIter() {
		var value any
		if json.Unmarshal([]byte(script.Text()), &value) == nil {
			values = append(values, value)
		}
	}
	return values
}

func findRecipeObject(data any) (map[string]any, bool) {
	switch value := data.(type) {
	case map[string]any:
		if isRecipeType(value) {
			return value, true
		}
		if graph, ok := value["@graph"].([]any); ok {
			return firstRecipeObject(graph)
		}
	case []any:
		return firstRecipeObject(value)
	}
	return nil, false
}

func firstRecipeObject(items []any) (map[string]any, bool) {
	for _, item := range items {
		if dict, ok := item.(map[string]any); ok && isRecipeType(dict) {
			return dict, true
		}
	}
	return nil, false
}

func isRecipeType(dict map[string]any) bool {
	switch typeValue := dict["@type"].(type) {
	case string:
		return typeValue == "Recipe"
	case []any:
		for _, item := range typeValue {
			if str, ok := item.(string); ok && str == "Recipe" {
				return true
			}
		}
	}
	return false
}

func parseRecipeMap(recipe map[string]any) recipeapp.Recipe {
	result := recipeapp.Recipe{
		Title:       stringField(recipe, "name"),
		Ingredients: extractIngredients(recipe),
		Steps:       extractSteps(recipe),
		ImageURL:    extractImageURL(recipe),
	}

	if prepTime := stringField(recipe, "prepTime"); prepTime != "" {
		result.PrepTime = FormatDuration(prepTime)
	}
	if cookTime := stringField(recipe, "cookTime"); cookTime != "" {
		result.CookTime = FormatDuration(cookTime)
	}
	if servings := extractServings(recipe); servings != nil {
		result.Servings = servings
	}

	return result
}

func stringField(dict map[string]any, key string) string {
	if value, ok := dict[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func extractIngredients(recipe map[string]any) []string {
	items, ok := recipe["recipeIngredient"].([]any)
	if !ok {
		return nil
	}
	var result []string
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = appendDecoded(result, text)
		}
	}
	return result
}

// appendDecoded adds the text with entities decoded, unless it is blank.
func appendDecoded(result []string, text string) []string {
	trimmed := strings.TrimSpace(htmlDecode(text))
	if trimmed == "" {
		return result
	}
	return append(result, trimmed)
}

func extractSteps(recipe map[string]any) []string {
	var result []string
	switch value := recipe["recipeInstructions"].(type) {
	case string:
		for _, line := range strings.Split(value, "\n") {
			result = appendDecoded(result, line)
		}
	case []any:
		for _, item := range value {
			result = appendInstruction(result, item)
		}
	}
	return result
}

func appendInstruction(result []string, item any) []string {
	switch step := item.(type) {
	case string:
		return appendDecoded(result, step)
	case map[string]any:
		if stringField(step, "@type") == "HowToSection" {
			return appendSection(result, step)
		}
		return appendStepText(result, step)
	}
	return result
}

func appendSection(result []string, section map[string]any) []string {
	items, ok := section["itemListElement"].([]any)
	if !ok {
		return result
	}
	for _, item := range items {
		if step, ok := item.(map[string]any); ok {
			result = appendStepText(result, step)
		}
	}
	return result
}

func appendStepText(result []string, step map[string]any) []string {
	if text := stringField(step, "text"); text != "" {
		return append(result, htmlDecode(text))
	}
	return result
}

func extractImageURL(recipe map[string]any) string {
	return imageURLFrom(firstOrSelf(recipe["image"]))
}

func imageURLFrom(image any) string {
	switch value := image.(type) {
	case string:
		return value
	case map[string]any:
		if address, ok := value["url"].(string); ok {
			return address
		}
	}
	return ""
}

func extractServings(recipe map[string]any) *int {
	switch value := firstOrSelf(recipe["recipeYield"]).(type) {
	case float64:
		count := int(value)
		return &count
	case string:
		return positiveInt(value)
	}
	return nil
}

// firstOrSelf unwraps fields that schema.org allows as a value or a list.
func firstOrSelf(field any) any {
	if list, ok := field.([]any); ok && len(list) > 0 {
		return list[0]
	}
	return field
}

func positiveInt(text string) *int {
	if count := firstInt(text); count > 0 {
		return &count
	}
	return nil
}

var digitsRegex = regexp.MustCompile(`\d+`)

func firstInt(text string) int {
	match := digitsRegex.FindString(text)
	if match == "" {
		return 0
	}
	return parseCount(match)
}

// parseCount treats unreadable numbers in scraped pages as zero.
func parseCount(text string) int {
	count, err := strconv.Atoi(text)
	if err != nil {
		return 0
	}
	return count
}

// FormatDuration converts an ISO 8601 duration (e.g. "PT1H30M") to a human-readable string.
func FormatDuration(iso string) string {
	upper := strings.ToUpper(strings.TrimSpace(iso))
	if !strings.HasPrefix(upper, "P") {
		return ""
	}

	remaining := upper[1:]
	if idx := strings.Index(remaining, "T"); idx >= 0 {
		remaining = remaining[idx+1:]
	}

	var hours, minutes int

	if idx := strings.Index(remaining, "H"); idx >= 0 {
		hours = parseCount(remaining[:idx])
		remaining = remaining[idx+1:]
	}
	if idx := strings.Index(remaining, "M"); idx >= 0 {
		minutes = parseCount(remaining[:idx])
	}

	if hours == 0 && minutes == 0 {
		return ""
	}

	var parts []string
	if hours > 0 {
		parts = append(parts, quantity(hours, "hr"))
	}
	if minutes > 0 {
		parts = append(parts, quantity(minutes, "min"))
	}
	return strings.Join(parts, " ")
}

func quantity(count int, unit string) string {
	if count > 1 {
		unit += "s"
	}
	return strconv.Itoa(count) + " " + unit
}

func extractFromMicrodata(document *goquery.Document) (recipeapp.Recipe, bool) {
	var recipe recipeapp.Recipe
	for _, element := range document.Find("[itemprop]").EachIter() {
		applyMicrodata(element, &recipe)
	}
	found := len(recipe.Ingredients) > 0 || len(recipe.Steps) > 0 || recipe.Title != ""
	if !found {
		return recipeapp.Recipe{}, false
	}
	return recipe, true
}

func applyMicrodata(element *goquery.Selection, recipe *recipeapp.Recipe) {
	switch element.AttrOr("itemprop", "") {
	case "recipeIngredient", "ingredients":
		recipe.Ingredients = appendLines(recipe.Ingredients, trimmedText(element))
	case "recipeInstructions":
		recipe.Steps = appendLines(recipe.Steps, strings.Split(trimmedText(element), "\n")...)
	case "name":
		recipe.Title = cmp.Or(recipe.Title, trimmedText(element))
	case "image":
		recipe.ImageURL = cmp.Or(recipe.ImageURL, element.AttrOr("src", ""), element.AttrOr("content", ""))
	case "prepTime":
		applyDuration(element, &recipe.PrepTime)
	case "cookTime":
		applyDuration(element, &recipe.CookTime)
	case "recipeYield":
		if servings := positiveInt(cmp.Or(element.AttrOr("content", ""), trimmedText(element))); servings != nil {
			recipe.Servings = servings
		}
	}
}

func appendLines(result []string, lines ...string) []string {
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func applyDuration(element *goquery.Selection, duration *string) {
	if value := cmp.Or(element.AttrOr("content", ""), element.AttrOr("datetime", "")); value != "" {
		*duration = FormatDuration(value)
	}
}

func trimmedText(element *goquery.Selection) string { return strings.TrimSpace(element.Text()) }

// htmlDecode also turns non-breaking spaces into ordinary ones, so that later matching sees them.
func htmlDecode(text string) string {
	return strings.ReplaceAll(html.UnescapeString(text), "\u00a0", " ")
}
