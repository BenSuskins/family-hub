package httpapi

import (
	"encoding/base64"
	"io"
	"net/http"
	"strings"

	"github.com/bensuskins/family-hub/internal/cleanup"
)

var allowedImageContentTypes = map[string]struct{}{
	"image/png":  {},
	"image/jpeg": {},
	"image/gif":  {},
	"image/webp": {},
}

// Ignore the client-supplied Content-Type to prevent stored XSS via image routes.
func detectImageContentType(imageBytes []byte) (string, bool) {
	contentType := http.DetectContentType(imageBytes)
	if _, ok := allowedImageContentTypes[contentType]; !ok {
		return "", false
	}
	return contentType, true
}

func encodeDataURI(contentType string, imageBytes []byte) string {
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(imageBytes)
}

// Callers must re-validate the decoded image via detectImageContentType before serving.
func decodeDataURI(dataURI string) ([]byte, bool) {
	withoutPrefix, ok := strings.CutPrefix(dataURI, "data:")
	if !ok {
		return nil, false
	}
	parts := strings.SplitN(withoutPrefix, ";base64,", 2)
	if len(parts) != 2 {
		return nil, false
	}
	imageBytes, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}
	return imageBytes, true
}

func readUploadedImage(
	writer http.ResponseWriter,
	request *http.Request,
	field string,
	maxBytes int,
) (imageBytes []byte, contentType string, ok bool) {
	file, _, err := request.FormFile(field)
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "missing "+field+" file")
		return nil, "", false
	}
	defer cleanup.Close(file)

	imageBytes, err = io.ReadAll(io.LimitReader(file, int64(maxBytes)+1))
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "failed to read file", err)
		return nil, "", false
	}
	if len(imageBytes) > maxBytes {
		writeJSONError(writer, http.StatusBadRequest, "image exceeds size limit")
		return nil, "", false
	}

	contentType, ok = detectImageContentType(imageBytes)
	if !ok {
		writeJSONError(writer, http.StatusBadRequest, "unsupported image format")
		return nil, "", false
	}
	return imageBytes, contentType, true
}
