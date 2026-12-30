package httpapi

import (
	"context"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/go-chi/chi/v5"
)

type recipeImageReader interface {
	FindImageData(context.Context, string) (string, error)
}
type ImageHandler struct {
	recipeRepo recipeImageReader
}

func NewImageHandler(recipeRepo recipeImageReader) *ImageHandler {
	return &ImageHandler{recipeRepo: recipeRepo}
}

func (i *ImageHandler) ServeRecipeImage(writer http.ResponseWriter, request *http.Request) {
	i.serveRecipeImage(writer, request, chi.URLParam(request, "id"))
}

func (i *ImageHandler) serveRecipeImage(writer http.ResponseWriter, request *http.Request, recipeID string) {
	imageData, err := i.recipeRepo.FindImageData(request.Context(), recipeID)
	if err != nil || imageData == "" {
		writeJSONError(writer, http.StatusNotFound, "recipe image not found")
		return
	}

	imageBytes, found := decodeDataURI(imageData)
	if !found {
		writeJSONError(writer, http.StatusNotFound, "recipe image not found")
		return
	}

	mimeType, found := detectImageContentType(imageBytes)
	if !found {
		writeJSONError(writer, http.StatusNotFound, "recipe image not found")
		return
	}

	variant := parseImageVariant(request.URL.Query().Get("size"))
	etag := imageETag(imageBytes, variant)
	writer.Header().Set("ETag", etag)
	writer.Header().Set("Cache-Control", "private, max-age=86400")

	if etagMatches(request, etag) {
		writer.WriteHeader(http.StatusNotModified)
		return
	}

	if variant == imageVariantThumb {
		if thumbBytes, thumbType, rendered := thumbnailFor(etag, imageBytes); rendered {
			imageBytes, mimeType = thumbBytes, thumbType
		}
	}

	writer.Header().Set("Content-Type", mimeType)
	httpresponse.Write(writer, imageBytes)
}
