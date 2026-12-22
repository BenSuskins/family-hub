package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestDomainAndApplicationDependencies(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot find test directory")
	}
	internal := filepath.Dir(filepath.Dir(file))
	for _, layer := range []string{"domain", "application"} {
		err := filepath.WalkDir(filepath.Join(internal, layer), func(path string, entry fs.DirEntry, walkError error) error {
			if walkError != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return walkError
			}
			return checkImports(t, layer, path)
		})
		assert.NoError(t, err)
	}
}

func importProblem(layer, name string) string {
	application := strings.Contains(name, "/internal/application/")
	switch {
	case layer == "application" && application:
		return "another application package"
	case strings.HasSuffix(name, "/internal/models"):
		return "shared transport models"
	case layer == "domain" && application, slices.Contains([]string{"database/sql", "net/http"}, name):
		return "adapter or transport package"
	}
	for _, adapter := range []string{"repository", "handlers", "server", "services"} {
		if strings.Contains(name, "/internal/"+adapter) {
			return "adapter or transport package"
		}
	}
	return ""
}

func checkImports(t *testing.T, layer, path string) error {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, imported := range parsed.Imports {
		name, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return err
		}
		if problem := importProblem(layer, name); problem != "" {
			t.Errorf("%s imports %s %s", path, problem, name)
		}
	}
	return nil
}
