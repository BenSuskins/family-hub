package recipeimport

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/bensuskins/family-hub/internal/cleanup"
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

func (e *Extractor) oembedEndpointFor(rawURL string) (string, bool) {
	host := hostOf(rawURL)
	if endpoint, ok := e.oembedProviders[host]; ok {
		return endpoint, true
	}
	endpoint, ok := e.oembedProviders[registrableHost(host)]
	return endpoint, ok
}

// On TikTok, the oEmbed caption contains the recipe.
func (e *Extractor) extractViaOEmbed(ctx context.Context, endpoint, rawURL string) (recipeapp.Recipe, bool) {
	requestURL := endpoint + "?url=" + url.QueryEscape(rawURL)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return recipeapp.Recipe{}, false
	}
	request.Header.Set("User-Agent", defaultUserAgent)
	request.Header.Set("Accept", "application/json")

	response, err := e.client.Do(request)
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
func (e *Extractor) resolveShortLink(ctx context.Context, rawURL string) string {
	shortLinkURL, ok := shortLinkRequestURL(rawURL)
	if !ok {
		return rawURL
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, shortLinkURL, nil)
	if err != nil {
		return rawURL
	}
	request.Header.Set("User-Agent", userAgentForURL(shortLinkURL))

	response, err := e.client.Do(request)
	if err != nil {
		return rawURL
	}
	defer cleanup.Close(response.Body)
	safehttp.Drain(response.Body)

	if response.Request == nil || response.Request.URL == nil {
		return rawURL
	}
	resolved := response.Request.URL.String()
	if err := e.validateURL(ctx, resolved); err != nil {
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
func recordMetaProperty(element *goquery.Selection, properties map[string]string) {
	key := strings.ToLower(strings.TrimSpace(cmp.Or(element.AttrOr("property", ""), element.AttrOr("name", ""))))
	content := strings.TrimSpace(element.AttrOr("content", ""))
	if key == "" || content == "" {
		return
	}
	if _, exists := properties[key]; !exists {
		properties[key] = content
	}
}

func extractMetadata(document *goquery.Document) pageMetadata {
	properties := map[string]string{}
	for _, element := range document.Find("meta").EachIter() {
		recordMetaProperty(element, properties)
	}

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
		title = strings.TrimSpace(htmlDecode(document.Find("title").First().Text()))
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
func extractFromVideoJSONLD(document *goquery.Document) (recipeapp.Recipe, bool) {
	for _, raw := range jsonLDValues(document) {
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
func (e *Extractor) extractViaCaptionEmbed(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	origin, found := e.captionEmbedOriginFor(rawURL)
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
	if err := e.validateURL(ctx, embedURL); err != nil {
		return recipeapp.Recipe{}, false
	}

	document, _, err := e.fetchDocument(ctx, embedURL)
	if err != nil {
		return recipeapp.Recipe{}, false
	}

	return parseCaptionEmbed(document)
}

func (e *Extractor) captionEmbedOriginFor(rawURL string) (string, bool) {
	host := hostOf(rawURL)
	if origin, ok := e.captionEmbedOrigins[host]; ok {
		return origin, true
	}
	origin, ok := e.captionEmbedOrigins[registrableHost(host)]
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

func parseCaptionEmbed(document *goquery.Document) (recipeapp.Recipe, bool) {
	recipe := recipeapp.Recipe{ImageURL: embeddedMediaImage(document)}

	if caption := embeddedCaption(document); caption != "" {
		applyCaption(&recipe, cleanSocialCaption(caption))
	}
	if recipe.Title == "" && recipe.ImageURL == "" {
		return recipeapp.Recipe{}, false
	}
	return recipe, true
}

func embeddedMediaImage(document *goquery.Document) string {
	poster := document.Find(`img[class*="EmbeddedMediaImage"]:not([src=""])`).AttrOr("src", "")
	hosted := document.Find(`img[src*="cdninstagram"], img[src*="fbcdn"]`).AttrOr("src", "")
	return cmp.Or(poster, hosted)
}

func embeddedCaption(document *goquery.Document) string {
	username := trimmedText(document.Find(`[class*="CaptionUsername"]`).First())
	for _, element := range document.Find(`[class*="Caption"]:not([class*="CaptionUsername"])`).EachIter() {
		if caption := textWithLineBreaks(element.Get(0)); caption != "" {
			return strings.TrimSpace(strings.TrimPrefix(caption, username))
		}
	}
	return ""
}

// textWithLineBreaks preserves the line structure of a caption, which is what
// separates one ingredient from the next.
func textWithLineBreaks(node *html.Node) string {
	var builder strings.Builder
	for descendant := range node.Descendants() {
		switch {
		case descendant.Type == html.TextNode:
			builder.WriteString(descendant.Data)
		case slices.Contains([]string{"br", "p", "div", "li"}, descendant.Data):
			builder.WriteString("\n")
		}
	}
	return strings.TrimSpace(builder.String())
}
