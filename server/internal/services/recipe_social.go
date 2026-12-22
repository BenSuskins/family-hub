package services

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/bensuskins/family-hub/internal/cleanup"

	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"

	"golang.org/x/net/html"
)

// Social video platforms render their pages client side, so the usual
// JSON-LD / microdata scrape finds nothing. They do serve Open Graph tags to
// crawlers (and TikTok publishes an unauthenticated oEmbed endpoint), which is
// enough for a title, an image, and the caption — captions are where TikTok and
// Instagram cooks actually write the recipe.

const (
	defaultUserAgent = "Mozilla/5.0 (compatible; FamilyHub/1.0)"
	// Social hosts only serve Open Graph tags to recognised crawlers.
	crawlerUserAgent = "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)"
)

// defaultOEmbedProviders maps a registrable host to an oEmbed endpoint that
// works without an API key.
func defaultOEmbedProviders() map[string]string {
	return map[string]string{
		"tiktok.com": "https://www.tiktok.com/oembed",
	}
}

// defaultCaptionEmbedOrigins maps a host that publishes a public,
// server-rendered embed page — the only place a signed-out client can read the
// caption — to the constant origin those embeds are fetched from.
func defaultCaptionEmbedOrigins() map[string]string {
	return map[string]string{"instagram.com": "https://www.instagram.com/"}
}

// crawlerUserAgentHosts are served Open Graph tags only when the request looks
// like a social crawler.
var crawlerUserAgentHosts = map[string]bool{
	"instagram.com": true,
	"tiktok.com":    true,
	"facebook.com":  true,
	"fb.watch":      true,
	"threads.net":   true,
	"threads.com":   true,
	"pinterest.com": true,
	"pin.it":        true,
}

func hostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

func registrableHost(host string) string {
	labels := strings.Split(host, ".")
	if len(labels) <= 2 {
		return host
	}
	return strings.Join(labels[len(labels)-2:], ".")
}

func userAgentForURL(rawURL string) string {
	host := hostOf(rawURL)
	if crawlerUserAgentHosts[host] || crawlerUserAgentHosts[registrableHost(host)] {
		return crawlerUserAgent
	}
	return defaultUserAgent
}

type oembedResponse struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	ThumbnailURL string `json:"thumbnail_url"`
}

func (extractor *RecipeExtractor) oembedEndpointFor(rawURL string) (string, bool) {
	host := hostOf(rawURL)
	if endpoint, ok := extractor.oembedProviders[host]; ok {
		return endpoint, true
	}
	endpoint, ok := extractor.oembedProviders[registrableHost(host)]
	return endpoint, ok
}

// On TikTok, the oEmbed caption contains the recipe.
func (extractor *RecipeExtractor) extractViaOEmbed(ctx context.Context, endpoint, rawURL string) (recipeapp.Recipe, bool) {
	requestURL := endpoint + "?url=" + url.QueryEscape(rawURL)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return recipeapp.Recipe{}, false
	}
	request.Header.Set("User-Agent", defaultUserAgent)
	request.Header.Set("Accept", "application/json")

	response, err := extractor.client.Do(request)
	if err != nil {
		return recipeapp.Recipe{}, false
	}
	defer cleanup.Close(response.Body)

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return recipeapp.Recipe{}, false
	}

	var payload oembedResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 512*1024)).Decode(&payload); err != nil {
		return recipeapp.Recipe{}, false
	}

	caption := cleanSocialCaption(payload.Title)
	if caption == "" && payload.ThumbnailURL == "" {
		return recipeapp.Recipe{}, false
	}

	recipe := recipeapp.Recipe{ImageURL: payload.ThumbnailURL}
	applyCaption(&recipe, caption)
	if recipe.Title == "" {
		recipe.Title = payload.AuthorName
	}

	return recipe, recipe.Title != "" || recipe.ImageURL != ""
}

// resolveShortLink follows a share-sheet short link to its canonical URL so the
// oEmbed providers recognise it.
func (extractor *RecipeExtractor) resolveShortLink(ctx context.Context, rawURL string) string {
	shortLinkURL, ok := shortLinkRequestURL(rawURL)
	if !ok {
		return rawURL
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, shortLinkURL, nil)
	if err != nil {
		return rawURL
	}
	request.Header.Set("User-Agent", userAgentForURL(shortLinkURL))

	response, err := extractor.client.Do(request)
	if err != nil {
		return rawURL
	}
	defer cleanup.Close(response.Body)
	drainBody(response.Body)

	if response.Request == nil || response.Request.URL == nil {
		return rawURL
	}
	resolved := response.Request.URL.String()
	if err := extractor.validateURL(ctx, resolved); err != nil {
		return rawURL
	}
	return resolved
}

// shortLinkRequestURL reports whether a URL needs following before a platform
// will recognise it — the share-sheet hosts, plus TikTok's own /t/ short paths —
// and rebuilds it against a constant origin. Only the path survives, so the
// request cannot be steered to another host, port or scheme by the caller.
func shortLinkRequestURL(rawURL string) (string, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	path := strings.TrimPrefix(parsed.EscapedPath(), "/")

	switch {
	case host == "vm.tiktok.com":
		return "https://vm.tiktok.com/" + path, true
	case host == "vt.tiktok.com":
		return "https://vt.tiktok.com/" + path, true
	case registrableHost(host) == "tiktok.com" && strings.HasPrefix(parsed.EscapedPath(), "/t/"):
		return "https://www.tiktok.com/" + path, true
	}
	return "", false
}

type pageMetadata struct {
	Title       string
	ImageURL    string
	Description string
}

// recordMetaProperty keeps the first value for each property.
func recordMetaProperty(node *html.Node, properties map[string]string) {
	key := strings.ToLower(strings.TrimSpace(cmp.Or(getAttr(node, "property"), getAttr(node, "name"))))
	content := strings.TrimSpace(getAttr(node, "content"))
	if key == "" || content == "" {
		return
	}
	if _, exists := properties[key]; !exists {
		properties[key] = content
	}
}

func extractMetadata(document *html.Node) pageMetadata {
	properties := map[string]string{}
	var documentTitle string

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "meta" {
			recordMetaProperty(node, properties)
		}
		if node.Type == html.ElementNode && node.Data == "title" && documentTitle == "" {
			documentTitle = textContent(node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	first := func(keys ...string) string {
		for _, key := range keys {
			if value := properties[key]; value != "" {
				return htmlDecode(value)
			}
		}
		return ""
	}

	title := first("og:title", "twitter:title")
	if title == "" {
		title = strings.TrimSpace(htmlDecode(documentTitle))
	}

	return pageMetadata{
		Title:       title,
		ImageURL:    first("og:image", "og:image:secure_url", "og:image:url", "twitter:image", "twitter:image:src"),
		Description: first("og:description", "twitter:description", "description"),
	}
}

func resolveURL(baseURL, reference string) string {
	if reference == "" {
		return ""
	}
	if strings.HasPrefix(reference, "http://") || strings.HasPrefix(reference, "https://") {
		return reference
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return reference
	}
	resolved, err := base.Parse(reference)
	if err != nil {
		return reference
	}
	return resolved.String()
}

// extractFromVideoJSONLD handles pages whose only structured data describes a
// video (common on TikTok, Instagram Reels and YouTube).
func extractFromVideoJSONLD(document *html.Node) (recipeapp.Recipe, bool) {
	var scripts []string
	findJSONLDScripts(document, &scripts)

	for _, scriptContent := range scripts {
		var raw any
		if err := json.Unmarshal([]byte(scriptContent), &raw); err != nil {
			continue
		}
		video, found := findObjectOfType(raw, "VideoObject")
		if !found {
			continue
		}

		recipe := recipeapp.Recipe{
			Title:    htmlDecode(stringField(video, "name")),
			ImageURL: videoThumbnail(video),
		}
		if description := stringField(video, "description"); description != "" {
			applyCaption(&recipe, cleanSocialCaption(description))
		}
		if recipe.Title != "" || recipe.ImageURL != "" {
			return recipe, true
		}
	}

	return recipeapp.Recipe{}, false
}

func videoThumbnail(video map[string]any) string {
	if thumbnail := extractImageURL(map[string]any{"image": video["thumbnailUrl"]}); thumbnail != "" {
		return thumbnail
	}
	return extractImageURL(video)
}

func findObjectOfType(data any, wanted string) (map[string]any, bool) {
	switch value := data.(type) {
	case map[string]any:
		if objectHasType(value, wanted) {
			return value, true
		}
		if graph, ok := value["@graph"].([]any); ok {
			return firstObjectOfType(graph, wanted)
		}
	case []any:
		return firstObjectOfType(value, wanted)
	}
	return nil, false
}

func firstObjectOfType(items []any, wanted string) (map[string]any, bool) {
	for _, item := range items {
		if found, ok := findObjectOfType(item, wanted); ok {
			return found, true
		}
	}
	return nil, false
}

func objectHasType(dict map[string]any, wanted string) bool {
	switch typeValue := dict["@type"].(type) {
	case string:
		return typeValue == wanted
	case []any:
		for _, item := range typeValue {
			if str, ok := item.(string); ok && str == wanted {
				return true
			}
		}
	}
	return false
}

// Instagram's post page is a login wall for signed-out clients, but its embed
// page is server rendered and public. It carries the caption and the poster
// image, which is everything we can hope for from a Reel.
func (extractor *RecipeExtractor) extractViaCaptionEmbed(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	origin, found := extractor.captionEmbedOriginFor(rawURL)
	if !found {
		return recipeapp.Recipe{}, false
	}

	embedPath, found := captionEmbedPath(rawURL)
	if !found {
		return recipeapp.Recipe{}, false
	}

	// origin is one of our own constants and ends in "/", and embedPath is
	// built from a strictly matched post id, so the request cannot be steered
	// off the platform by the shared link.
	embedURL := origin + embedPath
	if err := extractor.validateURL(ctx, embedURL); err != nil {
		return recipeapp.Recipe{}, false
	}

	document, _, err := extractor.fetchDocument(ctx, embedURL)
	if err != nil {
		return recipeapp.Recipe{}, false
	}

	return parseCaptionEmbed(document)
}

func (extractor *RecipeExtractor) captionEmbedOriginFor(rawURL string) (string, bool) {
	host := hostOf(rawURL)
	if origin, ok := extractor.captionEmbedOrigins[host]; ok {
		return origin, true
	}
	origin, ok := extractor.captionEmbedOrigins[registrableHost(host)]
	return origin, ok
}

// postPathPattern matches an Instagram post path, capturing the post kind (one
// of four literals) and the shortcode. The shortcode charset is deliberately
// strict: it is the only part of the shared link that reaches the request.
var postPathPattern = regexp.MustCompile(`^/(p|reel|reels|tv)/([A-Za-z0-9_-]{1,64})(?:/|$)`)

func captionEmbedPath(rawURL string) (string, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}

	match := postPathPattern.FindStringSubmatch(parsed.EscapedPath())
	if match == nil {
		return "", false
	}
	return match[1] + "/" + match[2] + "/embed/captioned/", true
}

func parseCaptionEmbed(document *html.Node) (recipeapp.Recipe, bool) {
	recipe := recipeapp.Recipe{ImageURL: embeddedMediaImage(document)}

	if caption := embeddedCaption(document); caption != "" {
		applyCaption(&recipe, cleanSocialCaption(caption))
	}
	if recipe.Title == "" && recipe.ImageURL == "" {
		return recipeapp.Recipe{}, false
	}
	return recipe, true
}

func embeddedMediaImage(document *html.Node) string {
	var fallback string
	var found string

	forEachElement(document, func(node *html.Node) {
		if found != "" || node.Data != "img" {
			return
		}
		source := getAttr(node, "src")
		if source == "" {
			return
		}
		if strings.Contains(getAttr(node, "class"), "EmbeddedMediaImage") {
			found = source
			return
		}
		if fallback == "" && (strings.Contains(source, "cdninstagram") || strings.Contains(source, "fbcdn")) {
			fallback = source
		}
	})

	if found != "" {
		return found
	}
	return fallback
}

func embeddedCaption(document *html.Node) string {
	var caption string
	var username string

	forEachElement(document, func(node *html.Node) {
		class := getAttr(node, "class")
		switch {
		case username == "" && strings.Contains(class, "CaptionUsername"):
			username = textContent(node)
		case caption == "" && strings.Contains(class, "Caption") && !strings.Contains(class, "CaptionUsername"):
			caption = textWithLineBreaks(node)
		}
	})

	caption = strings.TrimSpace(caption)
	if username != "" {
		caption = strings.TrimSpace(strings.TrimPrefix(caption, strings.TrimSpace(username)))
	}
	return caption
}

func forEachElement(node *html.Node, visit func(*html.Node)) {
	if node.Type == html.ElementNode {
		visit(node)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		forEachElement(child, visit)
	}
}

// textWithLineBreaks preserves the line structure of a caption, which is what
// separates one ingredient from the next.
func textWithLineBreaks(node *html.Node) string {
	var builder strings.Builder

	var collect func(*html.Node)
	collect = func(current *html.Node) {
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
		}
		if current.Type == html.ElementNode {
			switch current.Data {
			case "br", "p", "div", "li":
				builder.WriteString("\n")
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(node)

	return strings.TrimSpace(builder.String())
}
