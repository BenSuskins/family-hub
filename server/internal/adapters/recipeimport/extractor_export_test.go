package recipeimport

import (
	"context"
	"net/http"
)

// Skip URL validation so loopback httptest servers can be used.
func NewExtractorForTest(client *http.Client) *Extractor {
	return &Extractor{
		client:      client,
		validateURL: func(context.Context, string) error { return nil },
	}
}

func (e *Extractor) WithOEmbedProvider(host, endpoint string) *Extractor {
	if e.oembedProviders == nil {
		e.oembedProviders = map[string]string{}
	}
	e.oembedProviders[host] = endpoint
	return e
}

// WithCaptionEmbedOrigin enables the Instagram-style embed fallback for a stub
// host, pointing it at a stub origin (which must end in "/"), so the fallback
// can be exercised without leaving the test.
func (e *Extractor) WithCaptionEmbedOrigin(host, origin string) *Extractor {
	if e.captionEmbedOrigins == nil {
		e.captionEmbedOrigins = map[string]string{}
	}
	e.captionEmbedOrigins[host] = origin
	return e
}

func ShortLinkRequestURLForTest(rawURL string) (string, bool) {
	return shortLinkRequestURL(rawURL)
}

func CaptionEmbedPathForTest(rawURL string) (string, bool) {
	return captionEmbedPath(rawURL)
}
