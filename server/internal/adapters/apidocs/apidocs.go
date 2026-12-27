package apidocs

import (
	"embed"
	"net/http"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
)

//go:embed openapi.json assets/swagger-ui-bundle.js assets/swagger-ui.css
var files embed.FS

func Specification() []byte {
	return readEmbedded("openapi.json")
}

// readEmbedded reads a file that the go:embed directive guarantees is present.
func readEmbedded(path string) []byte {
	data, err := files.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return data
}

func SpecificationHandler(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	httpresponse.Write(writer, Specification())
}

func ExplorerHandler(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	httpresponse.Write(writer, []byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Family Hub API</title><link rel="stylesheet" href="/api/docs/swagger-ui.css"></head>
<body><div id="swagger-ui"></div><script src="/api/docs/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url: "/api/openapi.json", dom_id: "#swagger-ui", validatorUrl: null, persistAuthorization: false});</script></body></html>`))
}

func JavaScriptHandler(writer http.ResponseWriter, _ *http.Request) {
	serveAsset(writer, "assets/swagger-ui-bundle.js", "text/javascript; charset=utf-8")
}

func StylesheetHandler(writer http.ResponseWriter, _ *http.Request) {
	serveAsset(writer, "assets/swagger-ui.css", "text/css; charset=utf-8")
}

func serveAsset(writer http.ResponseWriter, path, contentType string) {
	data := readEmbedded(path)
	writer.Header().Set("Content-Type", contentType)
	httpresponse.Write(writer, data)
}
