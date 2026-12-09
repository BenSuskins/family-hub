package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"mime"
	"net/http"
	"strings"
	"testing"

	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/bensuskins/family-hub/internal/repository"
)

func TestOpenAPIRecipeImageBinaryContract(t *testing.T) {
	fixture := newContractFixture(t)
	ctx := context.Background()
	user, err := repository.NewUserRepository(fixture.database).FindByOIDCSubject(ctx, "member")
	if err != nil {
		t.Fatal(err)
	}
	recipes := repository.NewRecipeRepository(fixture.database)
	recipe, err := recipes.Create(ctx, recipeapp.SavedRecipe{Title: "Photo", CreatedByUserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageBytes.Bytes())
	if err := recipes.UpdateImage(ctx, recipe.ID, dataURI); err != nil {
		t.Fatal(err)
	}
	path := "/api/recipes/" + recipe.ID + "/image"
	full := fixture.request(t, http.MethodGet, path, "member", "", true)
	if full.Code != http.StatusOK || full.Header().Get("Content-Type") != "image/png" || !bytes.Equal(full.Body.Bytes(), imageBytes.Bytes()) {
		t.Fatalf("image response: status=%d content-type=%q bytes=%d", full.Code, full.Header().Get("Content-Type"), full.Body.Len())
	}
	etag := full.Header().Get("ETag")
	if etag == "" || full.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("image cache headers: %v", full.Header())
	}
	revalidated := fixture.request(t, http.MethodGet, path, "member", "", true, http.Header{"If-None-Match": {etag}})
	if revalidated.Code != http.StatusNotModified || revalidated.Body.Len() != 0 || revalidated.Header().Get("ETag") != etag {
		t.Fatalf("image revalidation: status=%d headers=%v bytes=%d", revalidated.Code, revalidated.Header(), revalidated.Body.Len())
	}
	missing := fixture.request(t, http.MethodGet, "/api/recipes/missing/image", "member", "", true)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing image: %d %s", missing.Code, missing.Body.String())
	}
}

func TestOpenAPIDatabaseBackupBinaryContract(t *testing.T) {
	fixture := newContractFixture(t)
	response := fixture.request(t, http.MethodGet, "/api/admin/backup", "admin", "", true)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/gzip" {
		t.Fatalf("backup: status=%d content-type=%q", response.Code, response.Header().Get("Content-Type"))
	}
	disposition, parameters, err := mime.ParseMediaType(response.Header().Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || !strings.HasSuffix(parameters["filename"], ".db.gz") {
		t.Fatalf("backup attachment header: %q", response.Header().Get("Content-Disposition"))
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var sqliteHeader [16]byte
	if _, err := io.ReadFull(reader, sqliteHeader[:]); err != nil {
		t.Fatal(err)
	}
	if string(sqliteHeader[:]) != "SQLite format 3\x00" {
		t.Fatalf("backup did not contain a SQLite database: header=%q", sqliteHeader)
	}
	if _, err := io.Copy(io.Discard, reader); err != nil {
		t.Fatalf("backup gzip stream did not finish: %v", err)
	}
}
