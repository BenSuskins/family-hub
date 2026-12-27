package recipeimport

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/bensuskins/family-hub/internal/cleanup"
	"golang.org/x/net/html"
)

type RecipeExtractor struct {
	client              *http.Client
	validateURL         func(context.Context, string) error
	oembedProviders     map[string]string
	captionEmbedOrigins map[string]string
}

// NewRecipeExtractor accepts a client that must enforce the same private-network
// and redirect protections as NewSafeHTTPClient. A nil client uses a safe default.
func NewRecipeExtractor(client *http.Client) *RecipeExtractor {
	if client == nil {
		client = safehttp.NewClient(15 * time.Second)
	}
	return &RecipeExtractor{
		client:              client,
		validateURL:         safehttp.ValidateExternalURL,
		oembedProviders:     defaultOEmbedProviders(),
		captionEmbedOrigins: defaultCaptionEmbedOrigins(),
	}
}

func (extractor *RecipeExtractor) fetchDocument(ctx context.Context, rawURL string) (*html.Node, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, rawURL, fmt.Errorf("creating request: %w", err)
	}
	request.Header.Set("User-Agent", userAgentForURL(rawURL))
	request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	request.Header.Set("Accept-Language", "en-GB,en;q=0.9")

	response, err := extractor.client.Do(request)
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
	document, err := html.Parse(limitedBody)
	if err != nil {
		return nil, finalURL, fmt.Errorf("parsing HTML: %w", err)
	}

	return document, finalURL, nil
}

func (extractor *RecipeExtractor) extractViaOEmbedFor(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	endpoint, ok := extractor.oembedEndpointFor(rawURL)
	if !ok {
		return recipeapp.Recipe{}, false
	}
	return extractor.extractViaOEmbed(ctx, endpoint, rawURL)
}

func extractStructuredRecipe(document *html.Node) (recipeapp.Recipe, bool) {
	if recipe, found := extractFromJSONLD(document); found {
		return recipe, true
	}
	if recipe, found := extractFromMicrodata(document); found {
		return recipe, true
	}
	return recipeapp.Recipe{}, false
}

func extractFromJSONLD(document *html.Node) (recipeapp.Recipe, bool) {
	for _, raw := range jsonLDValues(document) {
		if recipeMap, found := findRecipeObject(raw); found {
			return parseRecipeMap(recipeMap), true
		}
	}
	return recipeapp.Recipe{}, false
}

// jsonLDValues decodes every JSON-LD script in the page, leaving out invalid ones.
func jsonLDValues(document *html.Node) []any {
	var scripts []string
	findJSONLDScripts(document, &scripts)
	var values []any
	for _, script := range scripts {
		var value any
		if json.Unmarshal([]byte(script), &value) == nil {
			values = append(values, value)
		}
	}
	return values
}

func findJSONLDScripts(node *html.Node, results *[]string) {
	if isJSONLDScript(node) {
		*results = append(*results, node.FirstChild.Data)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		findJSONLDScripts(child, results)
	}
}

func isJSONLDScript(node *html.Node) bool {
	return node.Type == html.ElementNode && node.Data == "script" &&
		getAttr(node, "type") == "application/ld+json" &&
		node.FirstChild != nil && node.FirstChild.Type == html.TextNode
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

func extractFromMicrodata(document *html.Node) (recipeapp.Recipe, bool) {
	var recipe recipeapp.Recipe
	collectMicrodata(document, &recipe)
	found := len(recipe.Ingredients) > 0 || len(recipe.Steps) > 0 || recipe.Title != ""
	if !found {
		return recipeapp.Recipe{}, false
	}
	return recipe, true
}

func collectMicrodata(node *html.Node, recipe *recipeapp.Recipe) {
	if node.Type == html.ElementNode {
		applyMicrodata(node, recipe)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		collectMicrodata(child, recipe)
	}
}

func applyMicrodata(node *html.Node, recipe *recipeapp.Recipe) {
	switch getAttr(node, "itemprop") {
	case "recipeIngredient", "ingredients":
		recipe.Ingredients = appendLines(recipe.Ingredients, textContent(node))
	case "recipeInstructions":
		recipe.Steps = appendLines(recipe.Steps, strings.Split(textContent(node), "\n")...)
	case "name":
		recipe.Title = cmp.Or(recipe.Title, textContent(node))
	case "image":
		recipe.ImageURL = cmp.Or(recipe.ImageURL, getAttr(node, "src"), getAttr(node, "content"))
	case "prepTime":
		applyDuration(node, &recipe.PrepTime)
	case "cookTime":
		applyDuration(node, &recipe.CookTime)
	case "recipeYield":
		if servings := positiveInt(cmp.Or(getAttr(node, "content"), textContent(node))); servings != nil {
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

func applyDuration(node *html.Node, duration *string) {
	if value := cmp.Or(getAttr(node, "content"), getAttr(node, "datetime")); value != "" {
		*duration = FormatDuration(value)
	}
}

func getAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val
		}
	}
	return ""
}

func textContent(node *html.Node) string {
	var builder strings.Builder
	var collect func(*html.Node)
	collect = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(node)
	return strings.TrimSpace(builder.String())
}

func htmlDecode(text string) string {
	replacer := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", "\"",
		"&#39;", "'",
		"&apos;", "'",
		"&nbsp;", " ",
	)
	return replacer.Replace(text)
}
