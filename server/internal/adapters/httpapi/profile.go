package httpapi

import (
	"context"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/go-chi/chi/v5"
)

const maxAvatarBytes = 2 * 1024 * 1024

type avatarReader interface {
	FindAvatarData(context.Context, string) (string, error)
}

type ProfileHandler struct {
	userRepo avatarReader
}

func NewProfileHandler(userRepo avatarReader) *ProfileHandler {
	return &ProfileHandler{userRepo: userRepo}
}

func (handler *ProfileHandler) Serve(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	userID := chi.URLParam(request, "userID")

	avatarData, err := handler.userRepo.FindAvatarData(ctx, userID)
	if err != nil || avatarData == "" {
		writeJSONError(writer, http.StatusNotFound, "avatar not found")
		return
	}

	imageBytes, found := decodeDataURI(avatarData)
	if !found {
		writeJSONError(writer, http.StatusNotFound, "avatar not found")
		return
	}

	mimeType, found := detectImageContentType(imageBytes)
	if !found {
		writeJSONError(writer, http.StatusNotFound, "avatar not found")
		return
	}

	writer.Header().Set("Content-Type", mimeType)
	httpresponse.Write(writer, imageBytes)
}
