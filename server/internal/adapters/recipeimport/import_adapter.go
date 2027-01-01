package recipeimport

import (
	"context"

	"github.com/PuerkitoBio/goquery"
	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
)

type recipePage struct{ document *goquery.Document }

func (r recipePage) Structured() (recipeapp.Recipe, bool) {
	return extractStructuredRecipe(r.document)
}

func (r recipePage) Video() (recipeapp.Recipe, bool) { return extractFromVideoJSONLD(r.document) }

func (r recipePage) Metadata() recipeapp.Metadata {
	metadata := extractMetadata(r.document)
	return recipeapp.Metadata{Title: metadata.Title, ImageURL: metadata.ImageURL, Description: metadata.Description}
}

func (e *Extractor) Validate(ctx context.Context, rawURL string) error {
	return e.validateURL(ctx, rawURL)
}

func (e *Extractor) Resolve(ctx context.Context, rawURL string) string {
	return e.resolveShortLink(ctx, rawURL)
}

func (e *Extractor) Load(ctx context.Context, rawURL string) (recipeapp.Page, string, error) {
	document, finalURL, err := e.fetchDocument(ctx, rawURL)
	if err != nil {
		return nil, finalURL, err
	}
	return recipePage{document: document}, finalURL, nil
}

func (e *Extractor) OEmbed(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	return e.extractViaOEmbedFor(ctx, rawURL)
}

func (e *Extractor) CaptionEmbed(ctx context.Context, rawURL string) (recipeapp.Recipe, bool) {
	return e.extractViaCaptionEmbed(ctx, rawURL)
}

func (e *Extractor) CleanCaption(value string) string { return cleanSocialCaption(value) }

func (e *Extractor) ApplyCaption(recipe recipeapp.Recipe, caption string) recipeapp.Recipe {
	applyCaption(&recipe, caption)
	return recipe
}

func (e *Extractor) ResolveURL(base, reference string) string {
	return resolveURL(base, reference)
}
