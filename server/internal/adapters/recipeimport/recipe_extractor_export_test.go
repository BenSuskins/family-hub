package recipeimport

import (
	"context"
	"net/http"
)

// Skip URL validation so loopback httptest servers can be used.
func NewRecipeExtractorForTest(client *http.Client) *RecipeExtractor {
	return &RecipeExtractor{
		client:      client,
		validateURL: func(context.Context, string) error { return nil },
	}
}

func (extractor *RecipeExtractor) WithOEmbedProvider(host, endpoint string) *RecipeExtractor {
	if extractor.oembedProviders == nil {
		extractor.oembedProviders = map[string]string{}
	}
	extractor.oembedProviders[host] = endpoint
	return extractor
}

// WithCaptionEmbedOrigin enables the Instagram-style embed fallback for a stub
// host, pointing it at a stub origin (which must end in "/"), so the fallback
// can be exercised without leaving the test.
func (extractor *RecipeExtractor) WithCaptionEmbedOrigin(host, origin string) *RecipeExtractor {
	if extractor.captionEmbedOrigins == nil {
		extractor.captionEmbedOrigins = map[string]string{}
	}
	extractor.captionEmbedOrigins[host] = origin
	return extractor
}

func ShortLinkRequestURLForTest(rawURL string) (string, bool) {
	return shortLinkRequestURL(rawURL)
}

func CaptionEmbedPathForTest(rawURL string) (string, bool) {
	return captionEmbedPath(rawURL)
}
